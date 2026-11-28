package main

import (
	"strings"
	"testing"
)

func TestRunRejectsUnknownCommand(t *testing.T) {
	if err := run([]string{"graph-writer"}); err == nil {
		t.Fatal("run(graph-writer) sem erro, esperado comando desconhecido")
	} else if !strings.Contains(err.Error(), "desconhecido") {
		t.Fatalf("run(graph-writer) erro = %q, esperado menção a comando desconhecido", err)
	}
}

func TestRunServeRejectsExtraArgs(t *testing.T) {
	if err := run([]string{"serve", "extra"}); err == nil {
		t.Fatal("run(serve extra) sem erro, esperado falha")
	}
}
