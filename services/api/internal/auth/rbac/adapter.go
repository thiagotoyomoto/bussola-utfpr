package rbac

import (
	"context"
	"fmt"

	"github.com/casbin/casbin/v2/model"
	"github.com/casbin/casbin/v2/persist"
	pgxadapter "github.com/gtoxlili/pgx-adapter"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fieldCount é o número de colunas v0..v5 da tabela casbin_rule. O
// gtoxlili/pgx-adapter exige que toda regra tenha exatamente essa quantidade de
// campos, mas o modelo RBAC usa 3 campos em `p` (sub, obj, act) e 2 em `g`
// (_, _). policyAdapter faz a ponte: preenche as colunas restantes com string
// vazia ao gravar e recorta ao carregar, mantendo a policy em memória com o
// tamanho definido no modelo. O schema continua sendo o do adapter (v0..v5).
const fieldCount = 6

// policyAdapter envolve o pgx-adapter para compatibilizar regras de tamanhos
// diferentes com a tabela de colunas fixas. Todas as operações de banco
// continuam delegadas ao pgx-adapter, exceto LoadPolicy/SavePolicy, que
// precisam normalizar as linhas lidas/gravadas.
type policyAdapter struct {
	adapter    *pgxadapter.Adapter
	pool       *pgxpool.Pool
	tableName  string
	tokenCount map[string]int
}

var _ persist.Adapter = (*policyAdapter)(nil)

func newPolicyAdapter(ctx context.Context, pool *pgxpool.Pool, tableName string, m model.Model) (*policyAdapter, error) {
	adapter, err := pgxadapter.NewAdapter(ctx, pool, pgxadapter.WithTableName(tableName))
	if err != nil {
		return nil, err
	}
	return &policyAdapter{
		adapter:    adapter,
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

func (a *policyAdapter) LoadPolicy(m model.Model) error {
	query := fmt.Sprintf(
		`SELECT ptype, v0, v1, v2, v3, v4, v5 FROM %s`,
		pgx.Identifier{a.tableName}.Sanitize(),
	)
	rows, err := a.pool.Query(context.Background(), query)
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
	ctx := context.Background()
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("rbac: begin save policy: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	table := pgx.Identifier{a.tableName}.Sanitize()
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
	padded, err := a.padRule(ptype, rule)
	if err != nil {
		return err
	}
	return a.adapter.AddPolicy("", ptype, padded)
}

func (a *policyAdapter) RemovePolicy(_ string, ptype string, rule []string) error {
	padded, err := a.padRule(ptype, rule)
	if err != nil {
		return err
	}
	return a.adapter.RemovePolicy("", ptype, padded)
}

func (a *policyAdapter) RemoveFilteredPolicy(_ string, ptype string, fieldIndex int, fieldValues ...string) error {
	if fieldIndex < 0 || fieldIndex > fieldCount {
		return fmt.Errorf("rbac: invalid field index %d", fieldIndex)
	}
	padded := make([]string, fieldCount-fieldIndex)
	if len(fieldValues) > len(padded) {
		return fmt.Errorf("rbac: %d filter values do not fit %d columns", len(fieldValues), len(padded))
	}
	copy(padded, fieldValues)
	return a.adapter.RemoveFilteredPolicy("", ptype, fieldIndex, padded...)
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
