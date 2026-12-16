package contracts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestProfessorHTTPClientFindsByNormalizedEmail(t *testing.T) {
	professorID := uuid.New()
	unitID := uuid.New()
	var gotPath, gotQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query().Get("email")
		_ = json.NewEncoder(w).Encode(Professor{
			ID:                   professorID,
			OrganizationalUnitID: unitID,
			FullName:             "Ada Lovelace",
			Email:                "ada@utfpr.edu.br",
		})
	}))
	defer server.Close()

	client := NewProfessorHTTPClient(server.URL+"/", nil)
	got, err := client.FindProfessorByEmail(context.Background(), " Ada@UTFPR.edu.br ")
	if err != nil {
		t.Fatalf("FindProfessorByEmail() error = %v", err)
	}
	if gotPath != ProfessorByEmailPath || gotQuery != "ada@utfpr.edu.br" {
		t.Fatalf("path/email = %q/%q", gotPath, gotQuery)
	}
	if got.ID != professorID || got.OrganizationalUnitID != unitID || got.FullName != "Ada Lovelace" || got.Email != "ada@utfpr.edu.br" {
		t.Fatalf("professor = %+v", got)
	}
}

func TestProfessorHTTPClientMapsNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer server.Close()

	client := NewProfessorHTTPClient(server.URL, nil)
	_, err := client.FindProfessorByEmail(context.Background(), "ninguem@utfpr.edu.br")
	if !errors.Is(err, ErrProfessorNotFound) {
		t.Fatalf("error = %v, want ErrProfessorNotFound", err)
	}
}

func TestProfessorHTTPClientRejectsInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"email":"ada@utfpr.edu.br"}`))
	}))
	defer server.Close()

	client := NewProfessorHTTPClient(server.URL, nil)
	if _, err := client.FindProfessorByEmail(context.Background(), "ada@utfpr.edu.br"); err == nil {
		t.Fatal("resposta sem id deveria falhar")
	}
}

func TestProfessorHTTPClientRequiresBaseURLAndEmail(t *testing.T) {
	client := NewProfessorHTTPClient("", nil)
	if _, err := client.FindProfessorByEmail(context.Background(), "ada@utfpr.edu.br"); err == nil {
		t.Fatal("base URL vazia deveria falhar")
	}
	client = NewProfessorHTTPClient("http://127.0.0.1:1", nil)
	if _, err := client.FindProfessorByEmail(context.Background(), " "); err == nil {
		t.Fatal("email vazio deveria falhar")
	}
}

func TestProfessorHTTPClientLinksUser(t *testing.T) {
	professorID := uuid.New()
	userID := uuid.New()
	var gotMethod, gotPath, gotUserID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		var payload struct {
			UserID string `json:"user_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		gotUserID = payload.UserID
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := NewProfessorHTTPClient(server.URL, nil)
	if err := client.LinkProfessorUser(context.Background(), professorID, userID); err != nil {
		t.Fatalf("LinkProfessorUser() error = %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("method = %q", gotMethod)
	}
	if gotPath != "/registry/v1/professor/"+professorID.String()+"/user" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotUserID != userID.String() {
		t.Fatalf("user_id = %q", gotUserID)
	}
}

func TestProfessorHTTPClientMapsLinkStatuses(t *testing.T) {
	professorID := uuid.New()
	userID := uuid.New()
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusNotFound, ErrProfessorNotFound},
		{http.StatusConflict, ErrProfessorUserConflict},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			client := NewProfessorHTTPClient(server.URL, nil)
			err := client.LinkProfessorUser(context.Background(), professorID, userID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}
