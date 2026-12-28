package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/chaserensberger/wingman/agent/session"
	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/store"
)

type directoryListing struct {
	Path    string           `json:"path"`
	Parent  string           `json:"parent,omitempty"`
	Entries []directoryEntry `json:"entries"`
}

type directoryEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

var errProjectBelongsToAnotherClient = errors.New("project belongs to another client")

func (s *Server) projectForClient(clientID, projectID string) (*store.Project, error) {
	project, err := s.store.GetProject(projectID)
	if err != nil {
		return nil, err
	}
	if project.ClientID != clientID {
		return nil, errProjectBelongsToAnotherClient
	}
	return project, nil
}

func (s *Server) authorizeProjectForRequest(w http.ResponseWriter, r *http.Request, projectID string) (*store.Project, bool) {
	clientID, err := s.resolveClientID(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return nil, false
	}
	project, err := s.projectForClient(clientID, projectID)
	if err != nil {
		if errors.Is(err, errProjectBelongsToAnotherClient) {
			s.writeError(w, http.StatusForbidden, err.Error())
		} else {
			s.writeError(w, http.StatusNotFound, err.Error())
		}
		return nil, false
	}
	return project, true
}

func (s *Server) handleListDirectories(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, "resolve home directory")
			return
		}
		dir = home
	}
	resolved, err := session.ResolveWorkDir(dir)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	entries, err := os.ReadDir(resolved)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	listing := directoryListing{Path: resolved, Entries: make([]directoryEntry, 0, len(entries))}
	if parent := filepath.Dir(resolved); parent != resolved {
		listing.Parent = parent
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !info.IsDir() {
			continue
		}
		listing.Entries = append(listing.Entries, directoryEntry{Name: entry.Name(), Path: filepath.Join(resolved, entry.Name())})
	}
	sort.Slice(listing.Entries, func(i, j int) bool {
		return strings.ToLower(listing.Entries[i].Name) < strings.ToLower(listing.Entries[j].Name)
	})
	writeJSON(w, http.StatusOK, listing)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	var req api.CreateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	path, err := session.ResolveWorkDir(req.Path)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" && path != "" {
		name = filepath.Base(path)
	}
	if name == "" {
		s.writeError(w, http.StatusBadRequest, "name is required when no directory is set")
		return
	}
	project := &store.Project{Name: name, Path: path}
	clientID, err := s.resolveClientID(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	project.ClientID = clientID

	if err := s.store.CreateProject(project); err != nil {
		if errors.Is(err, store.ErrProjectNameExists) {
			s.writeError(w, http.StatusConflict, err.Error())
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.changes.notify(project.ClientID, "project.created", project.ID)
	writeJSON(w, http.StatusCreated, apiProject(project))
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	var projects []*store.Project
	var err error
	clientID, err := s.resolveClientID(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	projects, err = s.store.ListProjectsByClient(clientID)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apiProjects(projects))
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	project, ok := s.authorizeProjectForRequest(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, apiProject(project))
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	project, ok := s.authorizeProjectForRequest(w, r, chi.URLParam(r, "id"))
	if !ok {
		return
	}

	var req api.UpdateProjectRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name != nil {
		project.Name = strings.TrimSpace(*req.Name)
	}
	if req.Path != nil {
		path, err := session.ResolveWorkDir(*req.Path)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		project.Path = path
	}
	if project.Name == "" {
		s.writeError(w, http.StatusBadRequest, "name is required")
		return
	}

	if err := s.store.UpdateProject(project); err != nil {
		if errors.Is(err, store.ErrProjectNameExists) {
			s.writeError(w, http.StatusConflict, err.Error())
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.changes.notify(project.ClientID, "project.updated", project.ID)
	writeJSON(w, http.StatusOK, apiProject(project))
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	projectID := chi.URLParam(r, "id")
	project, ok := s.authorizeProjectForRequest(w, r, projectID)
	if !ok {
		return
	}
	if err := s.store.DeleteProject(projectID); err != nil {
		s.writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.changes.notify(project.ClientID, "project.deleted", projectID)
	writeJSON(w, http.StatusOK, api.StatusResponse{Status: "deleted"})
}

func (s *Server) handleListProjectSessions(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	projectID := chi.URLParam(r, "id")
	if _, ok := s.authorizeProjectForRequest(w, r, projectID); !ok {
		return
	}
	sessions, err := s.store.ListSessionsByProject(projectID)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apiSessions(sessions))
}
