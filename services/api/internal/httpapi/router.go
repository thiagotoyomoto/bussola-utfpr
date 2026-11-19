// Package httpapi concentra o roteamento HTTP da API.
//
// O roteador raiz é um chi.Mux criado por New. Cada módulo de negócio
// (auth, registry, search, reconcile, ...) expõe dois pontos de integração:
//
//	Mount(r chi.Router) — registra as rotas no roteador compartilhado do
//	monolito, preservando prefixo + versão (ex.: /registry/v1/...).
//	Routes() chi.Router — devolve um roteador standalone com as mesmas rotas,
//	para rodar o módulo como microsserviço sem mudar código:
//
//		r := httpapi.New()
//		mod.Routes().Mount("/", r) // ou http.ListenAndServe(addr, mod.Routes())
//
// O versionamento usa subrouters chi: cada módulo monta
// r.Route("/<recurso>", ... r.Route("/v1", ...)). Uma futura v2 é um novo
// bloco r.Route("/v2", ...) dentro do mesmo recurso, sem tocar na v1.
package httpapi

import (
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Module é um módulo HTTP desacoplável.
//
// Mount registra as rotas do módulo (com prefixo e versão) no roteador
// compartilhado. É o que o monolito usa. Para extrair o módulo para um
// microsserviço, use o método Routes() do próprio módulo, que internamente
// cria um roteador via New e chama Mount.
type Module interface {
	Mount(r chi.Router)
}

// New devolve o roteador raiz com middlewares padrão do projeto.
func New() *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(60 * time.Second))
	return r
}

// Mount registra vários módulos no mesmo roteador raiz.
func Mount(r chi.Router, modules ...Module) {
	for _, m := range modules {
		m.Mount(r)
	}
}
