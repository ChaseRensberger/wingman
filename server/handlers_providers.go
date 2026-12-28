package server

import (
	"encoding/json"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/providers"
	"github.com/chaserensberger/wingman/store"
)

func (s *Server) handleListProviders(w http.ResponseWriter, r *http.Request) {
	registry, release, ok := s.requestProviders(w, r)
	if !ok {
		return
	}
	defer release()
	providers := registry.List()
	dtos := make([]ProviderDTO, 0, len(providers))
	for _, meta := range providers {
		dtos = append(dtos, s.providerToDTO(registry, meta))
	}
	writeJSON(w, http.StatusOK, dtos)
}

func (s *Server) handleGetProvider(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	registry, release, ok := s.requestProviders(w, r)
	if !ok {
		return
	}
	defer release()
	meta, err := registry.Get(name)
	if err != nil {
		s.writeError(w, http.StatusNotFound, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, s.providerToDTO(registry, meta))
}

type ProviderDTO struct {
	ID        string                `json:"id"`
	Name      string                `json:"name"`
	AuthTypes []provider.AuthType   `json:"auth_types,omitempty"`
	Auth      ProviderAuthStatusDTO `json:"auth"`
	Route     ProviderRouteDTO      `json:"route"`
}

type ProviderAuthStatusDTO struct {
	Configured bool   `json:"configured"`
	Source     string `json:"source"`
	Env        string `json:"env,omitempty"`
}

type ProviderRouteDTO struct {
	BaseURL       string `json:"base_url,omitempty"`
	BaseURLSource string `json:"base_url_source"`
	AuthEnabled   bool   `json:"auth_enabled"`
	AuthSource    string `json:"auth_source"`
}

func (s *Server) providerToDTO(registry *provider.Registry, meta provider.ProviderMeta) ProviderDTO {
	return ProviderDTO{
		ID:        meta.ID,
		Name:      meta.Name,
		AuthTypes: meta.AuthTypes,
		Auth:      s.providerAuthStatus(registry, meta.ID),
		Route:     s.providerRoute(registry, meta.ID),
	}
}

func (s *Server) providerRoute(registry *provider.Registry, providerID string) ProviderRouteDTO {
	baseURL, _ := registry.Catalog().GetProviderBaseURL(providerID)
	route := ProviderRouteDTO{
		BaseURL:       baseURL,
		BaseURLSource: "catalog",
		AuthEnabled:   true,
		AuthSource:    "default",
	}
	if cfg, ok := registry.Config(providerID); ok {
		if cfg.Options.BaseURL != "" {
			route.BaseURL = cfg.Options.BaseURL
			route.BaseURLSource = "config"
		}
		if cfg.Options.Auth != nil {
			route.AuthEnabled = *cfg.Options.Auth
			route.AuthSource = "config"
		}
	}
	return route
}

func (s *Server) providerAuthStatus(registry *provider.Registry, providerID string) ProviderAuthStatusDTO {
	if cfg, ok := registry.Config(providerID); ok && cfg.Options.Auth != nil && !*cfg.Options.Auth {
		return ProviderAuthStatusDTO{Configured: false, Source: "disabled"}
	}

	if s.store != nil {
		auth, err := s.store.GetAuth()
		if err == nil {
			if cred, ok := auth.Providers[providerID]; ok && credentialConfigured(cred) {
				return ProviderAuthStatusDTO{Configured: true, Source: "stored"}
			}
		}
	}

	if models, ok := registry.Catalog().GetModels(providerID); ok {
		for _, model := range models {
			for _, env := range model.Env {
				if os.Getenv(env) != "" {
					return ProviderAuthStatusDTO{Configured: true, Source: "env", Env: env}
				}
			}
		}
	}

	return ProviderAuthStatusDTO{Configured: false, Source: "none"}
}

type ProvidersAuthResponse struct {
	Providers map[string]ProviderAuthInfo `json:"providers"`
	UpdatedAt string                      `json:"updated_at,omitempty"`
}

type ProviderAuthInfo struct {
	Type       string `json:"type"`
	Configured bool   `json:"configured"`
}

func (s *Server) handleGetProvidersAuth(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	auth, err := s.store.GetAuth()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	resp := ProvidersAuthResponse{
		Providers: make(map[string]ProviderAuthInfo),
		UpdatedAt: auth.UpdatedAt,
	}

	for name, cred := range auth.Providers {
		resp.Providers[name] = ProviderAuthInfo{
			Type:       cred.Type,
			Configured: credentialConfigured(cred),
		}
	}

	writeJSON(w, http.StatusOK, resp)
}

func credentialConfigured(cred store.AuthCredential) bool {
	return (cred.Type == "oauth" && cred.Refresh != "") || cred.Key != ""
}

type SetProvidersAuthRequest struct {
	Providers map[string]store.AuthCredential `json:"providers"`
}

func (s *Server) handleSetProvidersAuth(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	var req SetProvidersAuthRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	auth, err := s.store.GetAuth()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	registry := s.modelProviders()
	for name, cred := range req.Providers {
		if !registry.IsValid(name) {
			s.writeError(w, http.StatusBadRequest, "unknown provider: "+name)
			return
		}
		auth.Providers[name] = cred
	}

	if err := s.store.SetAuth(auth); err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.changes.shared("provider.updated")
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeleteProviderAuth(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	providerName := chi.URLParam(r, "provider")

	if !s.modelProviders().IsValid(providerName) {
		s.writeError(w, http.StatusBadRequest, "unknown provider: "+providerName)
		return
	}

	auth, err := s.store.GetAuth()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if _, exists := auth.Providers[providerName]; !exists {
		s.writeError(w, http.StatusNotFound, "provider not configured: "+providerName)
		return
	}

	delete(auth.Providers, providerName)

	if err := s.store.SetAuth(auth); err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.changes.shared("provider.updated")

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ModelDTO is the API response shape for a single model. It exposes the
// normalized models.ModelInfo fields rather than the raw catalog schema,
// which changes frequently and contains internal pricing/limit details that
// are not part of the public API contract.
type ModelDTO struct {
	Provider          string   `json:"provider"`
	ID                string   `json:"id"`
	Variants          []string `json:"variants,omitempty"`
	ContextWindow     int      `json:"context_window,omitempty"`
	MaxOutput         int      `json:"max_output,omitempty"`
	Tools             bool     `json:"tools"`
	Images            bool     `json:"images"`
	Reasoning         bool     `json:"reasoning"`
	StructuredOutput  bool     `json:"structured_output"`
	InputCostPerMTok  float64  `json:"input_cost_per_mtok,omitempty"`
	OutputCostPerMTok float64  `json:"output_cost_per_mtok,omitempty"`
}

func modelToDTO(info models.ModelInfo) ModelDTO {
	variants := make([]string, len(info.Variants))
	for i, variant := range info.Variants {
		variants[i] = variant.ID
	}
	return ModelDTO{
		Provider:          info.Provider,
		ID:                info.ID,
		Variants:          variants,
		ContextWindow:     info.ContextWindow,
		MaxOutput:         info.MaxOutput,
		Tools:             info.Capabilities.Tools,
		Images:            info.Capabilities.Images,
		Reasoning:         info.Capabilities.Reasoning,
		StructuredOutput:  info.Capabilities.StructuredOutput,
		InputCostPerMTok:  info.InputCostPerMTok,
		OutputCostPerMTok: info.OutputCostPerMTok,
	}
}

func (s *Server) handleListProviderModels(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	registry, release, ok := s.requestProviders(w, r)
	if !ok {
		return
	}
	defer release()
	if !registry.IsValid(name) {
		s.writeError(w, http.StatusNotFound, "unknown provider: "+name)
		return
	}

	rawModels, _ := registry.Catalog().GetModels(name)

	dtos := make(map[string]ModelDTO, len(rawModels))
	for id := range rawModels {
		if info, ok := registry.Catalog().Get(name, id); ok {
			dtos[id] = modelToDTO(info)
		}
	}

	writeJSON(w, http.StatusOK, dtos)
}

func (s *Server) handleGetProviderModel(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	modelID := chi.URLParam(r, "model")

	registry, release, ok := s.requestProviders(w, r)
	if !ok {
		return
	}
	defer release()
	if !registry.IsValid(name) {
		s.writeError(w, http.StatusNotFound, "unknown provider: "+name)
		return
	}

	info, ok := registry.Catalog().Get(name, modelID)
	if !ok {
		s.writeError(w, http.StatusNotFound, "model not found: "+name+"/"+modelID)
		return
	}

	writeJSON(w, http.StatusOK, modelToDTO(info))
}
