package provider

import (
	"sync"

	"br.edu.utfpr.bussola/api/internal/auth/domain"
)

// Registry permite registrar Google, outro OIDC ou um provider custom sem
// mudar o serviço de login.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]domain.Provider
}

func NewRegistry(providers ...domain.Provider) *Registry {
	r := &Registry{providers: make(map[string]domain.Provider, len(providers))}
	for _, p := range providers {
		r.Register(p)
	}
	return r
}

func (r *Registry) Register(p domain.Provider) {
	if p == nil || p.Name() == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.Name()] = p
}

func (r *Registry) Get(name string) (domain.Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[name]
	return p, ok
}
