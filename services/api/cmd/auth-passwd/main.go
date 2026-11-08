// Comando auth-passwd cria uma conta local de e-mail e senha ou atualiza o
// hash de uma conta existente. É uma ferramenta administrativa: não existe
// auto-cadastro nem endpoint público de criação de conta.
//
// A senha é lida do STDIN. Em um terminal, o prompt não ecoa e pede
// confirmação; em pipe, a primeira linha é usada. A senha nunca é aceita por
// flag (para não aparecer na lista de processos) nem é logada.
//
// Uso:
//
//	go run ./cmd/auth-passwd --email admin@utfpr.edu.br
//	go run ./cmd/auth-passwd --name "Admin" admin@utfpr.edu.br
//	printf '%s\n' "$SENHA" | go run ./cmd/auth-passwd admin@utfpr.edu.br
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"br.edu.utfpr.bussola/api/internal/auth/hash"
	"br.edu.utfpr.bussola/api/internal/auth/provision"
	"br.edu.utfpr.bussola/api/internal/auth/store"
	"br.edu.utfpr.bussola/api/internal/shared/id"
)

const allowedEmailDomain = "utfpr.edu.br"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var (
		emailFlag = flag.String("email", "", "e-mail do usuário (ou primeiro argumento)")
		nameFlag  = flag.String("name", "", "nome exibido (padrão: parte local do e-mail)")
		dsnFlag   = flag.String("dsn", "", "DSN do PostgreSQL (padrão: DATABASE_URL ou DATABASE_DEFAULT_*)")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Uso: %s --email <email> [--name <nome>] [--dsn <dsn>]\n", os.Args[0])
		fmt.Fprintln(flag.CommandLine.Output(), "A senha é lida do STDIN sem eco e deve ter no mínimo 12 caracteres.")
		flag.PrintDefaults()
	}
	flag.Parse()

	email := strings.TrimSpace(*emailFlag)
	if email == "" && flag.NArg() > 0 {
		email = strings.TrimSpace(flag.Arg(0))
	}
	if email == "" {
		return errors.New("e-mail é obrigatório (--email ou primeiro argumento)")
	}

	password, err := readPassword(os.Stdin)
	if err != nil {
		return err
	}
	defer zero(password)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	dsn := strings.TrimSpace(*dsnFlag)
	if dsn == "" {
		dsn = databaseURL()
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("conectar ao banco: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("verificar conexão com o banco: %w", err)
	}

	hasher, err := hash.NewArgon2id(hash.Config{})
	if err != nil {
		return err
	}
	service, err := provision.New(store.NewPostgres(pool), hasher, id.Generator{}, []string{allowedEmailDomain})
	if err != nil {
		return err
	}

	result, err := service.Provision(ctx, email, *nameFlag, password)
	if err != nil {
		return err
	}

	action := "atualizado"
	if result.Created {
		action = "criado"
	}
	fmt.Printf("usuário %s %s; senha definida\n", result.User.Email, action)
	return nil
}

// readPassword lê a senha sem eco quando o STDIN é um terminal. Em pipe,
// consome a primeira linha (o pipe em si não ecoa).
func readPassword(stdin *os.File) ([]byte, error) {
	if term.IsTerminal(int(stdin.Fd())) {
		fmt.Fprint(os.Stderr, "Senha: ")
		password, err := term.ReadPassword(int(stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return nil, fmt.Errorf("ler senha: %w", err)
		}

		fmt.Fprint(os.Stderr, "Confirmar senha: ")
		confirm, err := term.ReadPassword(int(stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			zero(password)
			return nil, fmt.Errorf("ler confirmação de senha: %w", err)
		}
		defer zero(confirm)

		if subtle.ConstantTimeCompare(password, confirm) != 1 {
			zero(password)
			return nil, errors.New("senhas não conferem")
		}
		return password, nil
	}

	line, err := bufio.NewReader(stdin).ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		zero(line)
		return nil, fmt.Errorf("ler senha do STDIN: %w", err)
	}
	password := bytes.TrimRight(line, "\r\n")
	if len(password) == 0 {
		zero(line)
		return nil, errors.New("senha vazia: informe a senha no STDIN")
	}
	return password, nil
}

func zero(buffer []byte) {
	for i := range buffer {
		buffer[i] = 0
	}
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
