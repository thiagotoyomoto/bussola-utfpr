package scraper

import (
	"context"
	"os"
	"testing"
	"time"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

// Testes "live" só rodam com LATTES_LIVE_TEST=1 e o driver do Playwright
// instalado (`just api playwright-install`). Não fazem parte do CI.
func liveConfig() Config {
	return Config{
		Headless:           true,
		ChromiumPath:       os.Getenv("BUSSOLA_LATTES_CHROMIUM_PATH"),
		PageTimeout:        60 * time.Second,
		PageSettle:         4 * time.Second,
		SearchPageURL:      "https://buscatextual.cnpq.br/buscatextual/busca.do?metodo=apresentar",
		PreviewURLTemplate: "http://buscatextual.cnpq.br/buscatextual/preview.do?metodo=apresentar&id={lattesId}",
		ProfileURLTemplate: "http://lattes.cnpq.br/{lattesId}",
		MaxHits:            30,
		IncludeMasters:     true,
	}
}

func TestLiveFindIdentity(t *testing.T) {
	if os.Getenv("LATTES_LIVE_TEST") != "1" {
		t.Skip("defina LATTES_LIVE_TEST=1 para rodar contra o CNPq")
	}
	cfg := liveConfig()
	browser := NewBrowser(cfg)
	defer browser.Close()

	result, err := New(browser, cfg).FindIdentity(
		context.Background(),
		"Marcelo Mikosz Gonçalves",
		"Universidade Tecnológica Federal do Paraná",
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("identidade: %+v", result)
	if result.LattesID10 == "" || result.LattesID16 == "" {
		t.Fatalf("identidade incompleta: %+v", result)
	}
}

func TestLiveFetchCurriculum(t *testing.T) {
	if os.Getenv("LATTES_LIVE_TEST") != "1" {
		t.Skip("defina LATTES_LIVE_TEST=1 para rodar contra o CNPq")
	}
	cfg := liveConfig()
	browser := NewBrowser(cfg)
	defer browser.Close()

	fetched, err := New(browser, cfg).FetchCurriculum(context.Background(), idsForLiveTest())
	if err != nil {
		t.Fatal(err)
	}
	content, err := NewCurriculumParser().Parse(fetched.HTML)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("currículo extraído (%d bytes de HTML): %s", len(fetched.HTML), content)
}

func TestLiveResolveID16ToID10(t *testing.T) {
	if os.Getenv("LATTES_LIVE_TEST") != "1" {
		t.Skip("defina LATTES_LIVE_TEST=1 para rodar contra o CNPq")
	}
	cfg := liveConfig()
	browser := NewBrowser(cfg)
	defer browser.Close()

	fetched, err := New(browser, cfg).FetchCurriculum(context.Background(), domain.CurriculumIDs{
		LattesID16: "7402826255407424",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("id10 resolvido: %s; url: %s", fetched.LattesID10, fetched.SourceURL)
	if fetched.LattesID10 != "K4763385J8" {
		t.Fatalf("LattesID10 = %q, quer K4763385J8", fetched.LattesID10)
	}
}

func idsForLiveTest() domain.CurriculumIDs {
	return domain.CurriculumIDs{LattesID10: "K4763385J8"}
}
