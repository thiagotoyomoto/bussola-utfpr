package scraper

import (
	"context"
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	"br.edu.utfpr.bussola/api/internal/lattes/domain"
)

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

// TestLiveCurriculumPublications valida o parser de publicações contra o HTML
// real do Lattes (currículo completo). Segue o padrão opcional dos demais
// testes live: só roda com LATTES_LIVE_TEST=1 e um Chromium do Playwright
// disponível. Complementa os fixtures capturados em testdata/.
func TestLiveCurriculumPublications(t *testing.T) {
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

	var parsed struct {
		Publications []struct {
			Category string `json:"category"`
			Title    string `json:"title"`
			Details  string `json:"details"`
			Year     string `json:"year"`
		} `json:"publications"`
	}
	if err := json.Unmarshal(content, &parsed); err != nil {
		t.Fatalf("decodificar publicações do currículo: %v", err)
	}
	if len(parsed.Publications) == 0 {
		t.Fatal("currículo real sem publicações extraídas")
	}

	withYear := 0
	for index, publication := range parsed.Publications {
		if publication.Category == "" || publication.Title == "" || publication.Details == "" {
			t.Fatalf("publicação %d incompleta: %+v", index, publication)
		}
		if _, technical := technicalCategories[publication.Category]; technical {
			t.Fatalf("categoria técnica %q não deveria estar em publications", publication.Category)
		}
		if publication.Year == "" {
			continue
		}
		year, err := strconv.Atoi(publication.Year)
		if err != nil || year < 1900 || year > 2100 {
			t.Fatalf("ano inválido na publicação %d: %q", index, publication.Year)
		}
		withYear++
	}

	t.Logf("publicações extraídas do currículo real: %d (%d com ano)", len(parsed.Publications), withYear)
	if withYear == 0 {
		t.Fatal("nenhuma publicação real com ano extraído")
	}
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
