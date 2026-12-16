package contracts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxProfessorLookupBody = 1 << 20

// ProfessorHTTPClient implementa ProfessorLookup chamando a API HTTP do
// registry. É a única ponte entre o auth e o cadastro de docentes.
type ProfessorHTTPClient struct {
	baseURL string
	client  *http.Client
}

func NewProfessorHTTPClient(baseURL string, client *http.Client) *ProfessorHTTPClient {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &ProfessorHTTPClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		client:  client,
	}
}

func (c *ProfessorHTTPClient) FindProfessorByEmail(ctx context.Context, email string) (*Professor, error) {
	if c == nil || c.baseURL == "" {
		return nil, errors.New("contracts: URL da API do registry não configurada")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil, errors.New("contracts: email é obrigatório")
	}

	endpoint := c.baseURL + ProfessorByEmailPath + "?email=" + url.QueryEscape(email)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("contracts: criar requisição de professor por email: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("contracts: buscar professor por email: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxProfessorLookupBody))
		return nil, ErrProfessorNotFound
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf(
			"contracts: buscar professor por email: status %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(body)),
		)
	}

	var professor Professor
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxProfessorLookupBody)).Decode(&professor); err != nil {
		return nil, fmt.Errorf("contracts: decodificar professor por email: %w", err)
	}
	if professor.ID == uuid.Nil || professor.Email == "" {
		return nil, errors.New("contracts: resposta de professor por email incompleta")
	}
	return &professor, nil
}

// LinkProfessorUser cria a associação professor_user no registry via API.
// A rota é idempotente para o mesmo par e retorna 409 em conflito de vínculo.
func (c *ProfessorHTTPClient) LinkProfessorUser(ctx context.Context, professorID, userID uuid.UUID) error {
	if c == nil || c.baseURL == "" {
		return errors.New("contracts: URL da API do registry não configurada")
	}
	if professorID == uuid.Nil || userID == uuid.Nil {
		return errors.New("contracts: professor_id e user_id são obrigatórios")
	}

	body, err := json.Marshal(struct {
		UserID string `json:"user_id"`
	}{UserID: userID.String()})
	if err != nil {
		return fmt.Errorf("contracts: serializar vínculo professor_user: %w", err)
	}

	endpoint := c.baseURL + "/registry/v1/professor/" + url.PathEscape(professorID.String()) + "/user"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("contracts: criar requisição de vínculo professor_user: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("contracts: vincular professor_user: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return nil
	case http.StatusNotFound:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return ErrProfessorNotFound
	case http.StatusConflict:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return ErrProfessorUserConflict
	default:
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf(
			"contracts: vincular professor_user: status %d: %s",
			resp.StatusCode,
			strings.TrimSpace(string(respBody)),
		)
	}
}
