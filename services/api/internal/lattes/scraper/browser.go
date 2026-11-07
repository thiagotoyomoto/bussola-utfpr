// Package scraper implementa o acesso ao CNPq com Playwright.
package scraper

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/playwright-community/playwright-go"
)

// ErrBrowserClosed é retornado quando se tenta usar um browser já fechado.
var ErrBrowserClosed = errors.New("playwright Lattes já foi finalizado")

// Config reúne os parâmetros do browser e das páginas do CNPq.
type Config struct {
	Headless           bool
	ChromiumPath       string
	PageTimeout        time.Duration
	PageSettle         time.Duration
	SearchPageURL      string
	PreviewURLTemplate string
	ProfileURLTemplate string
	MaxHits            int
	IncludeMasters     bool
}

// Browser é dona única da instância de Playwright/Browser no processo.
//
// Toda operação passa por Do, que serializa o acesso com um mutex. Assim há
// exatamente um processo de browser por processo da API, mesmo que novos
// consumidores chamem o scraper de goroutines diferentes. A inicialização é
// preguiçosa: o driver e o Chromium só sobem na primeira busca.
type Browser struct {
	cfg Config

	mu      sync.Mutex
	closed  bool
	started bool
	pw      *playwright.Playwright
	browser playwright.Browser
}

// NewBrowser cria a dona do browser. Nenhum processo é iniciado aqui.
func NewBrowser(cfg Config) *Browser {
	return &Browser{cfg: cfg}
}

// Do executa action na única instância do browser, serializando chamadas.
func (b *Browser) Do(ctx context.Context, action func(playwright.Browser) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	// A espera pelo mutex pode durar o processamento inteiro de outra
	// requisição; se o contexto foi cancelado nesse meio-tempo, não vale a pena
	// iniciar mais uma busca.
	if err := ctx.Err(); err != nil {
		return err
	}

	if b.closed {
		return ErrBrowserClosed
	}

	browser, err := b.ensureBrowser()
	if err != nil {
		return err
	}
	return action(browser)
}

// Close encerra o browser e o driver. É seguro chamar mais de uma vez.
func (b *Browser) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return nil
	}
	b.closed = true

	var closeErr error
	if b.browser != nil {
		if err := b.browser.Close(); err != nil {
			closeErr = fmt.Errorf("lattes: fechar browser: %w", err)
		}
		b.browser = nil
	}
	if b.pw != nil {
		if err := b.pw.Stop(); err != nil && closeErr == nil {
			closeErr = fmt.Errorf("lattes: parar Playwright: %w", err)
		}
		b.pw = nil
	}
	return closeErr
}

func (b *Browser) ensureBrowser() (playwright.Browser, error) {
	if b.browser != nil && b.browser.IsConnected() {
		return b.browser, nil
	}
	if b.browser != nil {
		_ = b.browser.Close()
		b.browser = nil
	}

	if b.pw == nil {
		pw, err := playwright.Run()
		if err != nil {
			return nil, fmt.Errorf(
				"lattes: iniciar Playwright (instale o driver com `just api playwright-install`): %w",
				err,
			)
		}
		b.pw = pw
	}

	options := playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(b.cfg.Headless),
		Args: []string{
			"--disable-blink-features=AutomationControlled",
			"--disable-dev-shm-usage",
		},
	}
	if b.cfg.ChromiumPath != "" {
		options.ExecutablePath = playwright.String(b.cfg.ChromiumPath)
	}

	browser, err := b.pw.Chromium.Launch(options)
	if err != nil {
		// Permite que a próxima chamada tente subir um novo driver/browser.
		_ = b.pw.Stop()
		b.pw = nil
		return nil, fmt.Errorf("lattes: iniciar Chromium: %w", err)
	}
	b.browser = browser
	if !b.started {
		b.started = true
		log.Printf(
			"lattes: Playwright iniciado (headless=%t, chromium=%q)",
			b.cfg.Headless,
			b.cfg.ChromiumPath,
		)
	}
	return browser, nil
}
