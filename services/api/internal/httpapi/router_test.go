package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

type stubModule struct {
	prefix string
}

func (s stubModule) Mount(r chi.Router) {
	prefix := s.prefix
	r.Route(prefix, func(r chi.Router) {
		r.Route("/v1", func(r chi.Router) {
			r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(prefix + "-v1"))
			})
		})
	})
}

func (s stubModule) Routes() chi.Router {
	r := New()
	s.Mount(r)
	return r
}

func TestMountRegistersVersionedSubrouters(t *testing.T) {
	r := New()
	Mount(r, stubModule{prefix: "/demo-a"}, stubModule{prefix: "/demo-b"})

	for _, target := range []string{"/demo-a/v1/ping", "/demo-b/v1/ping"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, esperado 200", target, rec.Code)
		}
	}
}

func TestModuleRoutesStandaloneForMicroservice(t *testing.T) {
	mod := stubModule{prefix: "/demo-a"}

	standalone := mod.Routes()
	rec := httptest.NewRecorder()
	standalone.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/demo-a/v1/ping", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("standalone: status = %d, esperado 200", rec.Code)
	}
	if rec.Body.String() != "/demo-a-v1" {
		t.Fatalf("standalone: corpo = %q", rec.Body.String())
	}

	gateway := New()
	gateway.Mount("/srv-a", standalone)
	rec = httptest.NewRecorder()
	gateway.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/srv-a/demo-a/v1/ping", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("remount: status = %d, esperado 200", rec.Code)
	}
}

func TestCORSAllowsLocalFrontend(t *testing.T) {
	r := New()
	r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("pong"))
	})

	preflight := httptest.NewRequest(http.MethodOptions, "/ping", nil)
	preflight.Header.Set("Origin", "http://localhost:5173")
	preflight.Header.Set("Access-Control-Request-Method", http.MethodGet)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, preflight)
	if rec.Code != http.StatusOK {
		t.Fatalf("preflight: status = %d, esperado 200", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("preflight: Allow-Origin = %q, esperado %q", got, "http://localhost:5173")
	}

	get := httptest.NewRequest(http.MethodGet, "/ping", nil)
	get.Header.Set("Origin", "http://localhost:5173")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, get)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("get: Allow-Origin = %q, esperado %q", got, "http://localhost:5173")
	}

	evil := httptest.NewRequest(http.MethodGet, "/ping", nil)
	evil.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, evil)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("origem não listada deve ficar sem Allow-Origin, obteve %q", got)
	}
}
