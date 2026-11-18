package rbac

import (
	"context"
	"fmt"
	"strings"

	"github.com/casbin/casbin/v2/model"
	"github.com/casbin/casbin/v2/persist"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fieldCount é o número de colunas v0..v5 da tabela auth.casbin_rule. O
// modelo RBAC usa 3 campos em `p` (sub, obj, act) e 2 em `g` (_, _).
// policyAdapter faz a ponte: preenche as colunas restantes com string vazia
// ao gravar e recorta ao carregar, mantendo a policy em memória com o tamanho
// definido no modelo. O schema continua sendo v0..v5, sem FKs para fora do
// schema `auth` (v0 guarda auth.users.id como texto, referência lógica).
const fieldCount = 6

// policyAdapter é o adapter Casbin sobre o Postgres, com tabela
// schema-qualificada (ex.: `auth.casbin_rule`). As escritas usam
// ON CONFLICT DO NOTHING para idempotência sob concorrência, e a DDL é
// versionada nas migrations (internal/auth/db/migrations/0007 e
// shared/0028); nenhum CREATE TABLE é executado aqui para não divergir da
// migration fonte de verdade.
type policyAdapter struct {
	pool       *pgxpool.Pool
	tableName  string
	tokenCount map[string]int
}

var (
	_ persist.Adapter            = (*policyAdapter)(nil)
	_ persist.ContextAdapter     = (*policyAdapter)(nil)
	_ persist.BatchAdapter       = (*policyAdapter)(nil)
	_ persist.ContextBatchAdapter = (*policyAdapter)(nil)
)

func newPolicyAdapter(ctx context.Context, pool *pgxpool.Pool, tableName string, m model.Model) (*policyAdapter, error) {
	if pool == nil {
		return nil, fmt.Errorf("rbac: pgx pool is required")
	}
	tableName = strings.TrimSpace(tableName)
	if tableName == "" {
		return nil, fmt.Errorf("rbac: table name is required")
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("rbac: ping pool: %w", err)
	}
	return &policyAdapter{
		pool:       pool,
		tableName:  tableName,
		tokenCount: tokenCounts(m),
	}, nil
}

// tokenCounts mapeia cada ptype (p/g) para a quantidade de campos definida no
// modelo. É usado para recortar as colunas v* ao carregar do banco.
func tokenCounts(m model.Model) map[string]int {
	counts := make(map[string]int)
	for _, section := range []string{"p", "g"} {
		for ptype, assertion := range m[section] {
			counts[ptype] = len(assertion.Tokens)
		}
	}
	return counts
}

// qualifiedTable devolve o nome da tabela com cada parte schema-qualificada
// e sanitizada (ex.: "auth.casbin_rule" -> `"auth"."casbin_rule"`).
func (a *policyAdapter) qualifiedTable() string {
	parts := strings.Split(a.tableName, ".")
	idents := make(pgx.Identifier, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// Remove aspas preexistentes para evitar dupla-quotagem.
		part = strings.Trim(part, `"`)
		if part != "" {
			idents = append(idents, part)
		}
	}
	if len(idents) == 0 {
		return pgx.Identifier{a.tableName}.Sanitize()
	}
	return idents.Sanitize()
}

func (a *policyAdapter) LoadPolicy(m model.Model) error {
	return a.LoadPolicyCtx(context.Background(), m)
}

func (a *policyAdapter) LoadPolicyCtx(ctx context.Context, m model.Model) error {
	query := fmt.Sprintf(
		`SELECT ptype, v0, v1, v2, v3, v4, v5 FROM %s`,
		a.qualifiedTable(),
	)
	rows, err := a.pool.Query(ctx, query)
	if err != nil {
		return fmt.Errorf("rbac: query policies: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			ptype                  string
			v0, v1, v2, v3, v4, v5 string
		)
		if err := rows.Scan(&ptype, &v0, &v1, &v2, &v3, &v4, &v5); err != nil {
			return fmt.Errorf("rbac: scan policy: %w", err)
		}

		fields := []string{v0, v1, v2, v3, v4, v5}
		size, ok := a.tokenCount[ptype]
		if !ok || size < 0 || size > len(fields) {
			size = len(fields)
		}
		line := append([]string{ptype}, fields[:size]...)
		if err := persist.LoadPolicyArray(line, m); err != nil {
			return fmt.Errorf("rbac: load policy %q: %w", ptype, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("rbac: iterate policies: %w", err)
	}
	return nil
}

func (a *policyAdapter) SavePolicy(m model.Model) error {
	return a.SavePolicyCtx(context.Background(), m)
}

func (a *policyAdapter) SavePolicyCtx(ctx context.Context, m model.Model) error {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("rbac: begin save policy: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	table := a.qualifiedTable()
	if _, err := tx.Exec(ctx, "TRUNCATE "+table+" RESTART IDENTITY"); err != nil {
		return fmt.Errorf("rbac: truncate policies: %w", err)
	}

	insert := fmt.Sprintf(
		`INSERT INTO %s (ptype, v0, v1, v2, v3, v4, v5)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		table,
	)
	for _, section := range []string{"p", "g"} {
		for ptype, assertion := range m[section] {
			for _, rule := range assertion.Policy {
				padded, err := a.padRule(ptype, rule)
				if err != nil {
					return err
				}
				args := append([]any{ptype}, stringsToAny(padded)...)
				if _, err := tx.Exec(ctx, insert, args...); err != nil {
					return fmt.Errorf("rbac: save policy %q: %w", ptype, err)
				}
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("rbac: commit save policy: %w", err)
	}
	return nil
}

func (a *policyAdapter) AddPolicy(_ string, ptype string, rule []string) error {
	return a.AddPolicyCtx(context.Background(), "", ptype, rule)
}

func (a *policyAdapter) AddPolicyCtx(ctx context.Context, _ string, ptype string, rule []string) error {
	padded, err := a.padRule(ptype, rule)
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		`INSERT INTO %s (ptype, v0, v1, v2, v3, v4, v5)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING`,
		a.qualifiedTable(),
	)
	args := append([]any{ptype}, stringsToAny(padded)...)
	if _, err := a.pool.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("rbac: add policy %q: %w", ptype, err)
	}
	return nil
}

func (a *policyAdapter) AddPolicies(_ string, ptype string, rules [][]string) error {
	return a.AddPoliciesCtx(context.Background(), "", ptype, rules)
}

func (a *policyAdapter) AddPoliciesCtx(ctx context.Context, _ string, ptype string, rules [][]string) error {
	if len(rules) == 0 {
		return nil
	}
	paddedRules := make([][]string, 0, len(rules))
	for _, rule := range rules {
		padded, err := a.padRule(ptype, rule)
		if err != nil {
			return err
		}
		paddedRules = append(paddedRules, padded)
	}
	query := fmt.Sprintf(
		`INSERT INTO %s (ptype, v0, v1, v2, v3, v4, v5)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING`,
		a.qualifiedTable(),
	)
	batch := &pgx.Batch{}
	for _, padded := range paddedRules {
		args := append([]any{ptype}, stringsToAny(padded)...)
		batch.Queue(query, args...)
	}
	br := a.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range paddedRules {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("rbac: add policies %q: %w", ptype, err)
		}
	}
	return nil
}

func (a *policyAdapter) RemovePolicy(_ string, ptype string, rule []string) error {
	return a.RemovePolicyCtx(context.Background(), "", ptype, rule)
}

func (a *policyAdapter) RemovePolicyCtx(ctx context.Context, _ string, ptype string, rule []string) error {
	padded, err := a.padRule(ptype, rule)
	if err != nil {
		return err
	}
	query := fmt.Sprintf(
		`DELETE FROM %s WHERE ptype = $1 AND v0 = $2 AND v1 = $3 AND v2 = $4 AND v3 = $5 AND v4 = $6 AND v5 = $7`,
		a.qualifiedTable(),
	)
	args := append([]any{ptype}, stringsToAny(padded)...)
	if _, err := a.pool.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("rbac: remove policy %q: %w", ptype, err)
	}
	return nil
}

func (a *policyAdapter) RemovePolicies(_ string, ptype string, rules [][]string) error {
	return a.RemovePoliciesCtx(context.Background(), "", ptype, rules)
}

func (a *policyAdapter) RemovePoliciesCtx(ctx context.Context, _ string, ptype string, rules [][]string) error {
	if len(rules) == 0 {
		return nil
	}
	query := fmt.Sprintf(
		`DELETE FROM %s WHERE ptype = $1 AND v0 = $2 AND v1 = $3 AND v2 = $4 AND v3 = $5 AND v4 = $6 AND v5 = $7`,
		a.qualifiedTable(),
	)
	batch := &pgx.Batch{}
	for _, rule := range rules {
		padded, err := a.padRule(ptype, rule)
		if err != nil {
			return err
		}
		args := append([]any{ptype}, stringsToAny(padded)...)
		batch.Queue(query, args...)
	}
	br := a.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range rules {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("rbac: remove policies %q: %w", ptype, err)
		}
	}
	return nil
}

func (a *policyAdapter) RemoveFilteredPolicy(_ string, ptype string, fieldIndex int, fieldValues ...string) error {
	return a.RemoveFilteredPolicyCtx(context.Background(), "", ptype, fieldIndex, fieldValues...)
}

func (a *policyAdapter) RemoveFilteredPolicyCtx(ctx context.Context, _ string, ptype string, fieldIndex int, fieldValues ...string) error {
	if fieldIndex < 0 || fieldIndex > fieldCount {
		return fmt.Errorf("rbac: invalid field index %d", fieldIndex)
	}
	// Normaliza para o schema fixo: preenche o restante com "" e ignora
	// valores vazios no WHERE (mesma semântica do pgx-adapter).
	cols := []string{"v0", "v1", "v2", "v3", "v4", "v5"}
	conditions := []string{"ptype = $1"}
	args := []any{ptype}
	for i, value := range fieldValues {
		if fieldIndex+i >= fieldCount {
			return fmt.Errorf("rbac: %d filter values do not fit %d columns", len(fieldValues), fieldCount-fieldIndex)
		}
		if value == "" {
			continue
		}
		conditions = append(conditions, fmt.Sprintf("%s = $%d", cols[fieldIndex+i], len(args)+1))
		args = append(args, value)
	}
	query := fmt.Sprintf(`DELETE FROM %s WHERE %s`, a.qualifiedTable(), strings.Join(conditions, " AND "))
	if _, err := a.pool.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("rbac: remove filtered policy %q: %w", ptype, err)
	}
	return nil
}

// padRule completa a regra com strings vazias até o schema de fieldCount
// colunas.
func (a *policyAdapter) padRule(ptype string, rule []string) ([]string, error) {
	if len(rule) > fieldCount {
		return nil, fmt.Errorf("rbac: rule for %q has %d fields; max is %d", ptype, len(rule), fieldCount)
	}
	padded := make([]string, fieldCount)
	copy(padded, rule)
	return padded, nil
}

func stringsToAny(values []string) []any {
	out := make([]any, len(values))
	for i, value := range values {
		out[i] = value
	}
	return out
}
