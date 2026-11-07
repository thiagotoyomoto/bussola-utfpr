package scraper

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/playwright-community/playwright-go"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

const (
	resultLinkSelector = "a[href^='javascript:abreDetalhe']"
	noResultsMarker    = "nenhum registro encontrado"
)

var id10InURLPattern = regexp.MustCompile(`(?:[?&]id=)([A-Za-z0-9]{10})(?:$|[&#/])`)

// Scraper navega no buscatextual do CNPq usando o browser compartilhado.
type Scraper struct {
	browser *Browser
	cfg     Config
}

// New cria o scraper sobre o browser único do processo.
func New(browser *Browser, cfg Config) *Scraper {
	return &Scraper{browser: browser, cfg: cfg}
}

// FindIdentity resolve nome + instituição para um currículo com nome exato.
func (s *Scraper) FindIdentity(ctx context.Context, fullName, institution string) (domain.Identity, error) {
	if strings.TrimSpace(fullName) == "" {
		return domain.Identity{}, errors.New("lattes: nome completo é obrigatório")
	}
	if strings.TrimSpace(institution) == "" {
		return domain.Identity{}, errors.New("lattes: instituição é obrigatória")
	}

	var identity domain.Identity
	err := s.browser.Do(ctx, func(browser playwright.Browser) error {
		browserContext, err := s.newContext(browser)
		if err != nil {
			return err
		}
		defer func() { _ = browserContext.Close() }()

		page, err := browserContext.NewPage()
		if err != nil {
			return fmt.Errorf("lattes: abrir página de busca: %w", err)
		}

		html, err := s.submitSearch(page, fullName, institution)
		if err != nil {
			return err
		}

		hit, err := pickHit(parseHits(html, s.cfg.MaxHits), fullName, institution)
		if err != nil {
			return err
		}

		fetched, err := s.fetchCurriculumFromContext(ctx, browserContext, domain.CurriculumIDs{
			LattesID10: hit.LattesID10,
		})
		if err != nil {
			return err
		}

		name := extractAuthoritativeName(fetched.HTML)
		if name == "" {
			name = hit.Name
		}
		id16 := fetched.LattesID16
		if id16 == "" {
			id16 = extractLattesID16(fetched.HTML)
		}
		if id16 == "" {
			return fmt.Errorf(
				"lattes: perfil %s não expôs um ID de 16 dígitos",
				hit.LattesID10,
			)
		}

		identity = domain.Identity{
			Name:       name,
			LattesID10: hit.LattesID10,
			LattesID16: id16,
			LattesURL:  s.profileURL(id16),
		}
		return nil
	})
	if err != nil {
		return domain.Identity{}, err
	}
	return identity, nil
}

// FetchCurriculum baixa o HTML completo do currículo.
func (s *Scraper) FetchCurriculum(ctx context.Context, ids domain.CurriculumIDs) (domain.FetchedCurriculum, error) {
	if err := ids.Validate(); err != nil {
		return domain.FetchedCurriculum{}, err
	}

	var fetched domain.FetchedCurriculum
	err := s.browser.Do(ctx, func(browser playwright.Browser) error {
		browserContext, err := s.newContext(browser)
		if err != nil {
			return err
		}
		defer func() { _ = browserContext.Close() }()

		fetched, err = s.fetchCurriculumFromContext(ctx, browserContext, ids)
		return err
	})
	if err != nil {
		return domain.FetchedCurriculum{}, err
	}
	return fetched, nil
}

func (s *Scraper) submitSearch(page playwright.Page, fullName, institution string) (string, error) {
	if _, err := page.Goto(s.cfg.SearchPageURL, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   milliseconds(s.cfg.PageTimeout),
	}); err != nil {
		return "", fmt.Errorf("lattes: abrir busca textual: %w", err)
	}

	if s.cfg.IncludeMasters {
		// O formulário vem com "Doutores" marcado; esta opção inclui Mestres.
		if err := page.Locator("#buscarDemais").Check(); err != nil {
			return "", fmt.Errorf("lattes: marcar demais pesquisadores: %w", err)
		}
	}
	if err := page.Locator("#textoBusca").Fill(strings.TrimSpace(fullName)); err != nil {
		return "", fmt.Errorf("lattes: preencher nome: %w", err)
	}

	// O filtro de instituição fica oculto até o checkbox ser marcado.
	if err := page.Locator("#filtro8").Check(); err != nil {
		return "", fmt.Errorf("lattes: marcar filtro de instituição: %w", err)
	}
	if err := page.Locator("#nomeInstAtividade").Fill(strings.TrimSpace(institution)); err != nil {
		return "", fmt.Errorf("lattes: preencher instituição: %w", err)
	}
	if err := page.Locator("#atividadeatual").Check(); err != nil {
		return "", fmt.Errorf("lattes: marcar atividade atual: %w", err)
	}
	if err := page.Locator("#modal_ativ_prof #preencheCategoriaNivelBolsa").Click(); err != nil {
		return "", fmt.Errorf("lattes: confirmar filtro de instituição: %w", err)
	}

	// Chamar a função do site deixa o callback do reCAPTCHA rodar antes do submit.
	if err := s.triggerSearch(page); err != nil {
		return "", err
	}

	if _, err := page.WaitForSelector(resultLinkSelector, playwright.PageWaitForSelectorOptions{
		Timeout: milliseconds(s.cfg.PageTimeout),
	}); err != nil {
		if !errors.Is(err, playwright.ErrTimeout) {
			return "", fmt.Errorf("lattes: aguardar resultados: %w", err)
		}
		html, contentErr := page.Content()
		if contentErr != nil {
			return "", fmt.Errorf("lattes: ler página sem resultados: %w", contentErr)
		}
		if strings.Contains(strings.ToLower(html), noResultsMarker) {
			return html, nil
		}
		return "", fmt.Errorf("lattes: timeout aguardando resultados: %w", err)
	}

	html, err := page.Content()
	if err != nil {
		return "", fmt.Errorf("lattes: ler resultados: %w", err)
	}
	return html, nil
}

func (s *Scraper) fetchCurriculumFromContext(
	ctx context.Context,
	browserContext playwright.BrowserContext,
	ids domain.CurriculumIDs,
) (domain.FetchedCurriculum, error) {
	if err := ctx.Err(); err != nil {
		return domain.FetchedCurriculum{}, err
	}

	page, err := browserContext.NewPage()
	if err != nil {
		return domain.FetchedCurriculum{}, fmt.Errorf("lattes: abrir página do currículo: %w", err)
	}
	defer func() { _ = page.Close() }()

	id10 := ids.LattesID10
	if id10 == "" {
		id10, err = s.resolveID10(page, ids.LattesID16)
		if err != nil {
			return domain.FetchedCurriculum{}, err
		}
	}

	if _, err := page.Goto(s.previewURL(id10), playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   milliseconds(s.cfg.PageTimeout),
	}); err != nil {
		return domain.FetchedCurriculum{}, fmt.Errorf("lattes: abrir preview %s: %w", id10, err)
	}
	s.settle(page)

	curriculumPage := page
	if hasFunction(page, "abreCV") {
		popup, popupErr := page.ExpectPopup(
			func() error {
				_, evalErr := page.Evaluate("abreCV()")
				return evalErr
			},
			playwright.PageExpectPopupOptions{Timeout: milliseconds(s.cfg.PageTimeout)},
		)
		if popupErr == nil {
			curriculumPage = popup
			defer func() { _ = popup.Close() }()
			if err := popup.WaitForLoadState(playwright.PageWaitForLoadStateOptions{
				State:   playwright.LoadStateDomcontentloaded,
				Timeout: milliseconds(s.cfg.PageTimeout),
			}); err != nil && !errors.Is(err, playwright.ErrTimeout) {
				return domain.FetchedCurriculum{}, fmt.Errorf("lattes: carregar currículo: %w", err)
			}
		}
	}

	s.settle(curriculumPage)

	html, err := curriculumPage.Content()
	if err != nil {
		return domain.FetchedCurriculum{}, fmt.Errorf("lattes: ler currículo: %w", err)
	}
	if strings.TrimSpace(html) == "" {
		return domain.FetchedCurriculum{}, fmt.Errorf(
			"%w: página vazia para %s",
			domain.ErrCurriculumNotFound, id10,
		)
	}

	id16 := extractLattesID16(html)
	if id16 == "" {
		id16 = ids.LattesID16
	}

	return domain.FetchedCurriculum{
		HTML: html,
		// A URL do popup carrega tokenCaptchar; usamos o preview estável.
		SourceURL:  s.previewURL(id10),
		LattesID10: id10,
		LattesID16: id16,
	}, nil
}

func (s *Scraper) resolveID10(page playwright.Page, id16 string) (string, error) {
	if _, err := page.Goto(s.profileURL(id16), playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   milliseconds(s.cfg.PageTimeout),
	}); err != nil {
		return "", fmt.Errorf("lattes: abrir perfil %s: %w", id16, err)
	}

	currentURL := page.URL()
	parsed, err := url.Parse(currentURL)
	if err == nil {
		if id10 := parsed.Query().Get("id"); id10 != "" {
			if match := id10InURLPattern.FindStringSubmatch("?id=" + id10); match != nil {
				return match[1], nil
			}
		}
	}
	if match := id10InURLPattern.FindStringSubmatch(currentURL); match != nil {
		return match[1], nil
	}
	return "", fmt.Errorf(
		"lattes: não foi possível resolver o ID de 10 caracteres a partir de %q",
		currentURL,
	)
}

func (s *Scraper) newContext(browser playwright.Browser) (playwright.BrowserContext, error) {
	browserContext, err := browser.NewContext(playwright.BrowserNewContextOptions{
		JavaScriptEnabled: playwright.Bool(true),
		IgnoreHttpsErrors: playwright.Bool(true),
		Locale:            playwright.String("pt-BR"),
		ServiceWorkers:    playwright.ServiceWorkerPolicyBlock,
	})
	if err != nil {
		return nil, fmt.Errorf("lattes: criar contexto do browser: %w", err)
	}

	if err := browserContext.Route("**/*", func(route playwright.Route) {
		switch route.Request().ResourceType() {
		case "image", "font", "media":
			_ = route.Abort()
		default:
			_ = route.Continue()
		}
	}); err != nil {
		_ = browserContext.Close()
		return nil, fmt.Errorf("lattes: configurar bloqueio de recursos: %w", err)
	}
	return browserContext, nil
}

func (s *Scraper) settle(page playwright.Page) {
	if s.cfg.PageSettle > 0 {
		page.WaitForTimeout(float64(s.cfg.PageSettle.Milliseconds()))
	}
}

// triggerSearch aguarda o script assíncrono do reCAPTCHA e chama buscar().
// Sem essa espera o CNPq responde "grecaptcha is not defined" quando o Google
// demora a carregar o api.js.
func (s *Scraper) triggerSearch(page playwright.Page) error {
	if err := s.waitForRecaptcha(page); err != nil {
		return err
	}
	if _, err := page.Evaluate("buscar()"); err != nil {
		if !strings.Contains(err.Error(), "grecaptcha is not defined") {
			return fmt.Errorf("lattes: enviar busca: %w", err)
		}

		// Corrida rara: o script aparece entre a espera e o evaluate.
		if waitErr := s.waitForRecaptcha(page); waitErr != nil {
			return waitErr
		}
		if _, retryErr := page.Evaluate("buscar()"); retryErr != nil {
			return fmt.Errorf("lattes: enviar busca: %w", retryErr)
		}
	}
	return nil
}

func (s *Scraper) waitForRecaptcha(page playwright.Page) error {
	_, err := page.WaitForFunction(
		`() => typeof window.grecaptcha !== 'undefined' &&
			typeof window.grecaptcha.ready === 'function' &&
			typeof window.grecaptcha.execute === 'function'`,
		nil,
		playwright.PageWaitForFunctionOptions{
			Timeout: milliseconds(s.cfg.PageTimeout),
			Polling: 250,
		},
	)
	if err != nil {
		return fmt.Errorf("lattes: reCAPTCHA não carregou a tempo: %w", err)
	}
	return nil
}

func (s *Scraper) previewURL(lattesID10 string) string {
	return strings.ReplaceAll(s.cfg.PreviewURLTemplate, "{lattesId}", lattesID10)
}

func (s *Scraper) profileURL(lattesID16 string) string {
	return strings.ReplaceAll(s.cfg.ProfileURLTemplate, "{lattesId}", lattesID16)
}

func hasFunction(page playwright.Page, functionName string) bool {
	value, err := page.Evaluate("typeof " + functionName + " === 'function'")
	if err != nil {
		return false
	}
	result, ok := value.(bool)
	return ok && result
}

func milliseconds(value time.Duration) *float64 {
	ms := float64(value.Milliseconds())
	return &ms
}
