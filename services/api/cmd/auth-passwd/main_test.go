package main

import (
	"os"
	"testing"
)

func TestReadPasswordFromPipe(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	defer reader.Close()

	if _, err := writer.WriteString("senha-de-teste\r\n"); err != nil {
		t.Fatalf("write password: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	password, err := readPassword(reader)
	if err != nil {
		t.Fatalf("readPassword() error = %v", err)
	}
	defer zero(password)

	if got := string(password); got != "senha-de-teste" {
		t.Fatalf("readPassword() = %q, want %q", got, "senha-de-teste")
	}
}

func TestReadPasswordRejectsEmptyPipe(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	defer reader.Close()
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	if _, err := readPassword(reader); err == nil {
		t.Fatal("readPassword() error = nil, want error")
	}
}

func TestZero(t *testing.T) {
	buffer := []byte("senha")
	zero(buffer)
	for i, b := range buffer {
		if b != 0 {
			t.Fatalf("zero() left byte %d = %d, want 0", i, b)
		}
	}
}
