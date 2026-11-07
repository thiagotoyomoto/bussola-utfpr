// Comando import-utfpr-staff cadastra a instituição UTFPR, o Departamento de
// Informática e os professores do departamento.
//
// Uso:
//
//	go run ./cmd/import-utfpr-staff
//	go run ./cmd/import-utfpr-staff -dry-run
//	go run ./cmd/import-utfpr-staff -csv professores.csv
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"br.edu.utfpr.bussola/api/internal/shared/utfpr"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var (
		csvPath     = flag.String("csv", "", "CSV com coluna name (padrão: catálogo embutido)")
		dsnFlag     = flag.String("dsn", "", "DSN do PostgreSQL (padrão: variáveis DATABASE_DEFAULT_*)")
		institution = flag.String("institution", utfpr.DefaultInstitutionName, "nome da instituição")
		department  = flag.String("department", utfpr.DefaultDepartmentName, "nome do departamento")
		dryRun      = flag.Bool("dry-run", false, "apenas valida o cadastro, sem gravar no banco")
	)
	flag.Parse()

	staff, err := utfpr.LoadFile(*csvPath, *institution, *department)
	if err != nil {
		return err
	}
	printSummary(staff)

	if *dryRun {
		fmt.Println("dry-run: cadastro válido; nada foi gravado")
		return nil
	}

	dsn := strings.TrimSpace(*dsnFlag)
	if dsn == "" {
		dsn = databaseURL()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("conectar ao banco: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("verificar conexão com o banco: %w", err)
	}

	result, err := utfpr.Import(ctx, pool, staff)
	if err != nil {
		return err
	}

	fmt.Printf(
		"importação concluída: instituição %s (%s), departamento %s (%s), %d professores novos, %d já existentes\n",
		staff.Institution,
		createdLabel(result.InstitutionCreated),
		staff.Department,
		createdLabel(result.DepartmentCreated),
		result.ProfessorsCreated,
		result.ProfessorsUnchanged,
	)
	return nil
}

func printSummary(staff utfpr.Staff) {
	fmt.Printf(
		"cadastro: instituição %q, departamento %q, %d professores\n",
		staff.Institution,
		staff.Department,
		len(staff.Professors),
	)
}

func createdLabel(created bool) string {
	if created {
		return "criada"
	}
	return "já existente"
}

func databaseURL() string {
	if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
		return dsn
	}

	u := &url.URL{
		Scheme: "postgres",
		User: url.UserPassword(
			env("DATABASE_DEFAULT_USERNAME", "postgres"),
			env("DATABASE_DEFAULT_PASSWORD", "postgres"),
		),
		Host: net.JoinHostPort(
			env("DATABASE_DEFAULT_HOST", "localhost"),
			env("DATABASE_DEFAULT_PORT", "5432"),
		),
		Path: "/" + env("DATABASE_DEFAULT_DATABASE", "postgres"),
	}

	query := u.Query()
	query.Set("sslmode", "disable")
	u.RawQuery = query.Encode()
	return u.String()
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
