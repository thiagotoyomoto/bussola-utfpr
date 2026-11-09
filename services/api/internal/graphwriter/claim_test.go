package graphwriter

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRetryBackoff(t *testing.T) {
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{0, 30 * time.Second},
		{1, 30 * time.Second},
		{2, 60 * time.Second},
		{3, 2 * time.Minute},
		{4, 4 * time.Minute},
		{8, time.Hour},
		{30, time.Hour},
	}
	for _, test := range tests {
		if got := retryBackoff(test.attempt); got != test.want {
			t.Fatalf("retryBackoff(%d) = %s; esperava %s", test.attempt, got, test.want)
		}
	}
}

func TestLeaseSeconds(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     int
	}{
		{0, 1},
		{time.Millisecond, 1},
		{time.Second, 1},
		{1500 * time.Millisecond, 2},
		{60 * time.Second, 60},
	}
	for _, test := range tests {
		if got := leaseSeconds(test.duration); got != test.want {
			t.Fatalf("leaseSeconds(%s) = %d; esperava %d", test.duration, got, test.want)
		}
	}
}

func TestErrorMessage(t *testing.T) {
	if got := errorMessage(nil); got != "erro desconhecido" {
		t.Fatalf("errorMessage(nil) = %q", got)
	}
	if got := errorMessage(errors.New("  ")); got != "erro desconhecido" {
		t.Fatalf("errorMessage(espaços) = %q", got)
	}
	long := strings.Repeat("a", maxErrorMessage+10)
	if got := errorMessage(errors.New(long)); len(got) != maxErrorMessage {
		t.Fatalf("tamanho da mensagem = %d; esperava %d", len(got), maxErrorMessage)
	}
}
