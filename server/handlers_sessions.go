package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/chaserensberger/wingman/agent/plugin"
	"github.com/chaserensberger/wingman/agent/run"
	"github.com/chaserensberger/wingman/agent/session"
	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/execution"
	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/catalog"
	provider "github.com/chaserensberger/wingman/models/providers"
	"github.com/chaserensberger/wingman/permission"
	"github.com/chaserensberger/wingman/plugin/protocol"
	"github.com/chaserensberger/wingman/plugins/orientation"
	"github.com/chaserensberger/wingman/skill"
	"github.com/chaserensberger/wingman/store"
	"github.com/chaserensberger/wingman/tool"
)

const defaultSessionTitle = "New session"

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	var req api.CreateSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	title := req.Title
	if title == "" {
		title = defaultSessionTitle
	}

	clientID, err := s.resolveClientID(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	workDir, projectID, err := s.resolveSessionLocation(clientID, req.WorkingDirectory, req.ProjectID)
	if err != nil {
		if errors.Is(err, errProjectBelongsToAnotherClient) {
			s.writeError(w, http.StatusForbidden, err.Error())
		} else {
			s.writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	sess := &store.Session{Title: title, WorkDir: workDir, ProjectID: projectID, ClientID: clientID}

	if err := s.store.CreateSession(sess); err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.changes.notify(sess.ClientID, "session.created", sess.ID)
	writeJSON(w, http.StatusCreated, apiSession(sess))
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	var sessions []*store.Session
	var err error

	clientID, err := s.resolveClientID(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	sessions, err = s.store.ListSessionsByClient(clientID)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	running, err := s.store.ListActiveSessionRuns(r.Context())
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	queued, err := s.store.ListQueuedSessionRunSessions(r.Context())
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	statuses := make(map[string]string, len(running)+len(queued))
	for _, id := range queued {
		statuses[id] = store.SessionRunStatusQueued
	}
	for _, run := range running {
		statuses[run.SessionID] = run.Status
	}
	result := apiSessions(sessions)
	for i := range result {
		result[i].RunStatus = statuses[result[i].ID]
		result[i].PendingInput = sessions[i].PendingInput
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")

	sess, ok := s.authorizeSessionForRequest(w, r, id)
	if !ok {
		return
	}

	history, err := s.sessionHistory(r.Context(), id)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	latestCall, err := s.store.LatestModelCall(r.Context(), id)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	notices, err := s.store.ListSessionNotices(r.Context(), id)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	detail := apiSessionDetail(sess, history, latestCall)
	detail.Notices, err = apiSessionEvents(notices)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleListSessionModelCalls(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}

	calls, err := s.store.ListModelCalls(r.Context(), id)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apiModelCalls(calls))
}

func (s *Server) handleGetSessionModelCallInput(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}
	input, err := s.store.GetModelCallInput(r.Context(), id, chi.URLParam(r, "callID"))
	if errors.Is(err, store.ErrModelCallNotFound) {
		s.writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	response := api.ModelCallInputResponse{}
	if input != nil {
		response.Input = &api.RecordedModelInput{System: input.System, Messages: input.Messages, Tools: input.Tools, ToolChoice: input.ToolChoice, OutputSchema: (*api.RecordedOutputSchema)(input.OutputSchema)}
		for _, source := range input.Instructions {
			response.Input.Instructions = append(response.Input.Instructions, api.RecordedInstructionSource(source))
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleListSessionToolUses(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}

	uses, err := s.store.ListToolUses(r.Context(), id)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apiToolUses(uses))
}

func (s *Server) sessionHistory(ctx context.Context, sessionID string) ([]models.Message, error) {
	storedMsgs, err := s.store.ListMessages(ctx, sessionID)
	if err != nil {
		if err == store.ErrSessionNotFound {
			return nil, fmt.Errorf("session not found: %s", sessionID)
		}
		return nil, fmt.Errorf("list messages: %w", err)
	}
	calls, err := s.store.ListModelCalls(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list model calls: %w", err)
	}
	callsByMessageID := make(map[string]store.ModelCall, len(calls))
	for _, call := range calls {
		if call.AssistantMessageID != "" {
			callsByMessageID[call.AssistantMessageID] = call
		}
	}

	history := make([]models.Message, len(storedMsgs))
	for i, sm := range storedMsgs {
		msg, err := session.StoredMessageToModel(sm)
		if err != nil {
			return nil, fmt.Errorf("unmarshal message: %w", err)
		}
		if call, ok := callsByMessageID[sm.ID]; ok {
			session.ApplyModelCall(&msg, call)
		}
		if msg.Metadata == nil {
			msg.Metadata = models.Meta{}
		}
		msg.Metadata["message_id"] = sm.ID
		if sm.RunID != "" {
			msg.Metadata["run_id"] = sm.RunID
		}
		history[i] = msg
	}
	if history == nil {
		history = []models.Message{}
	}
	return models.NormalizeMessages(history), nil
}

func (s *Server) handleRenameSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}

	var req api.RenameSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Title == "" {
		s.writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	if req.ExpectedVersion <= 0 {
		s.writeError(w, http.StatusBadRequest, "expected_version must be positive")
		return
	}
	sess, err := s.store.RenameSession(r.Context(), id, req.Title, req.ExpectedVersion)
	if s.writeSessionCommandError(w, err) {
		return
	}
	s.changes.notify(sess.ClientID, "session.updated", sess.ID)
	writeJSON(w, http.StatusOK, apiSession(sess))
}

func (s *Server) handleMoveSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	sess, ok := s.authorizeSessionForRequest(w, r, id)
	if !ok {
		return
	}
	var req api.MoveSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if (req.WorkingDirectory == nil) == (req.ProjectID == nil) {
		s.writeError(w, http.StatusBadRequest, "exactly one of working_directory or project_id is required")
		return
	}
	if req.ExpectedVersion <= 0 {
		s.writeError(w, http.StatusBadRequest, "expected_version must be positive")
		return
	}
	workingDirectory, projectID := "", ""
	if req.WorkingDirectory != nil {
		workingDirectory = *req.WorkingDirectory
	}
	if req.ProjectID != nil {
		projectID = *req.ProjectID
	}
	workDir, resolvedProjectID, err := s.resolveSessionLocation(sess.ClientID, workingDirectory, projectID)
	if err != nil {
		if errors.Is(err, errProjectBelongsToAnotherClient) {
			s.writeError(w, http.StatusForbidden, err.Error())
		} else {
			s.writeError(w, http.StatusBadRequest, err.Error())
		}
		return
	}
	sess, err = s.store.MoveSession(r.Context(), id, workDir, resolvedProjectID, req.ExpectedVersion)
	if s.writeSessionCommandError(w, err) {
		return
	}
	s.changes.notify(sess.ClientID, "session.updated", sess.ID)
	writeJSON(w, http.StatusOK, apiSession(sess))
}

func (s *Server) writeSessionCommandError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, store.ErrAggregateVersionConflict) {
		s.writeError(w, http.StatusConflict, err.Error())
		return true
	}
	if errors.Is(err, store.ErrSessionNotFound) {
		s.writeError(w, http.StatusNotFound, err.Error())
		return true
	}
	s.writeError(w, http.StatusInternalServerError, err.Error())
	return true
}

func (s *Server) resolveSessionLocation(clientID, workingDirectory, projectID string) (workDir string, resolvedProjectID string, err error) {
	if projectID != "" {
		if workingDirectory != "" {
			return "", "", fmt.Errorf("working_directory and project_id cannot both be set")
		}
		project, err := s.projectForClient(clientID, projectID)
		if err != nil {
			return "", "", err
		}
		return project.Path, project.ID, nil
	}
	workDir, err = session.ResolveWorkDir(workingDirectory)
	if err != nil {
		return "", "", err
	}
	return workDir, "", nil
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	sess, ok := s.authorizeSessionForRequest(w, r, id)
	if !ok {
		return
	}
	expectedVersion, err := strconv.ParseInt(r.URL.Query().Get("expected_version"), 10, 64)
	if err != nil || expectedVersion <= 0 {
		s.writeError(w, http.StatusBadRequest, "expected_version must be a positive integer")
		return
	}
	if err := s.store.PurgeSession(r.Context(), id, expectedVersion); err != nil {
		s.writeSessionCommandError(w, err)
		return
	}
	s.changes.notify(sess.ClientID, "session.deleted", id)
	s.events.closeSession(id)
	if err := s.runs.stopAndWait(r.Context(), id); err != nil {
		s.logger.Warn("wait for purged session worker", "session_id", id, "error", err)
		return
	}
	writeJSON(w, http.StatusOK, api.StatusResponse{Status: "deleted"})
}

func (s *Server) handleMessageSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.writeError(w, http.StatusNotImplemented, "persistence is disabled; use POST /run for ephemeral runs")
		return
	}
	id := chi.URLParam(r, "id")

	sess, err := s.store.GetSession(id)
	if err != nil {
		s.writeError(w, http.StatusNotFound, err.Error())
		return
	}
	clientID, err := s.resolveClientID(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if sess.ClientID != clientID {
		s.writeError(w, http.StatusForbidden, "session belongs to another client")
		return
	}

	var req api.MessageSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	s.admitSessionMessage(w, r, sess, req)
}

func (s *Server) handleListActions(w http.ResponseWriter, r *http.Request) {
	clientID := ""
	if !s.Ephemeral() {
		var err error
		clientID, err = s.resolveClientID(r)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	built, err := s.pluginActionsFor(r.Context(), protocol.Identity{ClientID: clientID, WorkDir: r.URL.Query().Get("working_directory")})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	actions := make([]api.Action, len(built))
	for i, action := range built {
		actions[i] = api.Action{ID: action.ID, Command: action.Command, Description: action.Description, InputSchema: action.InputSchema}
	}
	writeJSON(w, http.StatusOK, api.ActionsResponse{Actions: actions})
}

func (s *Server) pluginActions() ([]plugin.Action, error) {
	return s.pluginActionsFor(context.Background(), protocol.Identity{})
}

func (s *Server) pluginActionsFor(ctx context.Context, identity protocol.Identity) ([]plugin.Action, error) {
	plugins := s.runtimePlugins()
	scope, release, err := s.executionScope(ctx, identity.WorkDir)
	if err != nil {
		return nil, err
	}
	defer release()
	if scope != nil {
		identity.WorkDir = scope.WorkDir()
	}
	activation, err := s.acquirePlugins(ctx, scope, identity)
	if err != nil {
		return nil, err
	}
	if activation != nil {
		defer activation.Close(ctx)
		plugins = append(plugins, activation.Plugins()...)
	}
	if len(plugins) == 0 {
		return []plugin.Action{}, nil
	}
	generation, err := plugin.ActivateAll(plugins...)
	if err != nil {
		return nil, err
	}
	defer generation.Close(context.Background())
	return generation.Runtime().Actions, nil
}

func (s *Server) handleActionSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id, action := chi.URLParam(r, "id"), chi.URLParam(r, "action")
	sess, ok := s.authorizeSessionForRequest(w, r, id)
	if !ok {
		return
	}
	var req api.ActionSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.AgentID == "" {
		s.writeError(w, http.StatusBadRequest, "agent_id is required")
		return
	}
	if req.RequestID != "" && (strings.TrimSpace(req.RequestID) == "" || len(req.RequestID) > 200) {
		s.writeError(w, http.StatusBadRequest, "invalid request_id")
		return
	}
	if len(req.Input) > 0 && !json.Valid(req.Input) {
		s.writeError(w, http.StatusBadRequest, "input must be JSON")
		return
	}
	stored, pluginAgent, err := s.agentForRun(r, sess.WorkDir, req.AgentID)
	if err != nil {
		s.writeError(w, http.StatusNotFound, "agent not found: "+req.AgentID)
		return
	}
	effective := s.agentWithRequestModel(stored, req.ModelRef, req.ModelRoute)
	availableActions, err := s.pluginActionsFor(r.Context(), protocol.Identity{ClientID: sess.ClientID, SessionID: sess.ID, WorkDir: sess.WorkDir})
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	canonicalAction := ""
	for _, available := range availableActions {
		if available.ID == action || available.Command == action {
			canonicalAction = available.ID
			break
		}
	}
	if canonicalAction == "" {
		s.writeError(w, http.StatusNotFound, "action not found: "+action)
		return
	}
	candidate := store.SessionRun{SessionID: id, RequestID: req.RequestID, Kind: store.SessionRunKindAction, Action: canonicalAction, InputJSON: req.Input, Agent: *effective}
	if existing, err := s.findAdmissionRetry(r.Context(), sess, candidate); err != nil {
		s.writeError(w, http.StatusConflict, err.Error())
		return
	} else if existing != nil {
		if existing.Status == store.SessionRunStatusQueued {
			s.runs.wake(id)
		}
		writeJSON(w, http.StatusAccepted, api.ActionSessionResponse{RunID: existing.ID, Status: existing.Status, SessionVersion: sess.AggregateVersion})
		return
	}
	skills, _, err := s.resolveSkills(effective, sess.WorkDir)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	runtimeAgent := *effective
	draft := sessionDraft{PluginAgent: pluginAgent}
	validation, err := s.buildSessionWithStore(r.Context(), &runtimeAgent, sess, s.store, "", s.permissionRequests.prompter(sess.ID, ""), skills, &draft)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	actions, err := validation.Actions(r.Context())
	if err != nil {
		_ = validation.Close(context.Background())
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	known := false
	for _, available := range actions {
		if available.ID == canonicalAction {
			known = true
			break
		}
	}
	if !known {
		_ = validation.Close(context.Background())
		s.writeError(w, http.StatusNotFound, "action not found: "+action)
		return
	}
	if err := validation.Close(context.Background()); err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.captureRunDraft(&candidate, draft, sess.WorkDir); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	admission, err := s.store.AdmitSessionRun(r.Context(), candidate)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if admission.Created {
		s.events.publish(admission.QueuedEvent)
	}
	if admission.Run.Status == store.SessionRunStatusQueued {
		s.runs.wake(id)
	}
	writeJSON(w, http.StatusAccepted, api.ActionSessionResponse{RunID: admission.Run.ID, Status: admission.Run.Status, SessionVersion: admission.SessionVersion})
}

func (s *Server) admitSessionMessage(w http.ResponseWriter, r *http.Request, sess *store.Session, req api.MessageSessionRequest) {
	id := sess.ID
	// Serialize retries before plugin preparation so one request cannot repeat hook side effects.
	unlock, err := s.lockAdmission(r.Context(), id, req.RequestID)
	if err != nil {
		s.writeError(w, http.StatusRequestTimeout, err.Error())
		return
	}
	defer unlock()
	if req.Message == "" {
		s.writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	if req.RequestID != "" {
		if strings.TrimSpace(req.RequestID) == "" {
			s.writeError(w, http.StatusBadRequest, "request_id cannot be blank")
			return
		}
		if len(req.RequestID) > 200 {
			s.writeError(w, http.StatusBadRequest, "request_id must be 200 bytes or fewer")
			return
		}
	}
	if req.AgentID == "" {
		s.writeError(w, http.StatusBadRequest, "agent_id is required")
		return
	}

	storedAgent, pluginAgent, err := s.agentForRun(r, sess.WorkDir, req.AgentID)
	if err != nil {
		s.writeError(w, http.StatusNotFound, "agent not found: "+req.AgentID)
		return
	}

	effectiveAgent := s.agentWithRequestModel(storedAgent, req.ModelRef, req.ModelRoute)
	var outputSchemaJSON []byte
	if req.OutputSchema != nil {
		outputSchemaJSON, err = json.Marshal(req.OutputSchema)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, "invalid output schema")
			return
		}
	}
	candidate := store.SessionRun{
		SessionID: id, RequestID: req.RequestID, Message: req.Message,
		Agent: *effectiveAgent, OutputSchemaJSON: outputSchemaJSON,
		Completion: store.CompletionOptions{Remote: req.Completion.Remote, MaxContinuations: req.Completion.MaxContinuations},
	}
	if req.Completion.MaxContinuations < 0 {
		s.writeError(w, http.StatusBadRequest, "completion max_continuations cannot be negative")
		return
	}
	if existing, retryErr := s.findAdmissionRetry(r.Context(), sess, candidate); retryErr != nil {
		if errors.Is(retryErr, store.ErrSessionRunAdmissionConflict) {
			s.writeError(w, http.StatusConflict, retryErr.Error())
		} else {
			s.writeError(w, http.StatusInternalServerError, retryErr.Error())
		}
		return
	} else if existing != nil {
		if existing.Status == store.SessionRunStatusQueued {
			s.runs.wake(id)
		}
		writeJSON(w, http.StatusAccepted, api.MessageSessionResponse{RunID: existing.ID, Status: existing.Status, SessionVersion: sess.AggregateVersion})
		return
	}
	prepared, err := s.preparePluginPrompt(r.Context(), sess, req.AgentID, req.RequestID, req.Message)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	candidate.PreparedMessage = &prepared
	skills, _, err := s.resolveSkills(effectiveAgent, sess.WorkDir)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	runtimeAgent := *effectiveAgent
	draft := sessionDraft{PluginAgent: pluginAgent}
	validationSession, err := s.buildSessionWithStore(r.Context(), &runtimeAgent, sess, s.store, "", s.permissionRequests.prompter(sess.ID, ""), skills, &draft)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	validationCtx, validationCancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer validationCancel()
	if err := validationSession.Close(validationCtx); err != nil {
		s.logger.Error("close admission validation session", "session_id", sess.ID, "error", err)
		s.writeError(w, http.StatusInternalServerError, "close admission validation session")
		return
	}
	if err := s.captureRunDraft(&candidate, draft, sess.WorkDir); err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	admission, err := s.store.AdmitSessionRun(r.Context(), candidate)
	if err != nil {
		if errors.Is(err, store.ErrSessionRunAdmissionConflict) {
			s.writeError(w, http.StatusConflict, err.Error())
			return
		}
		if errors.Is(err, store.ErrSessionNotFound) {
			s.writeError(w, http.StatusNotFound, err.Error())
			return
		}
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if admission.Created {
		s.events.publish(admission.QueuedEvent)
	}
	if admission.Run.Status == store.SessionRunStatusQueued {
		s.runs.wake(id)
	}
	writeJSON(w, http.StatusAccepted, api.MessageSessionResponse{RunID: admission.Run.ID, Status: admission.Run.Status, SessionVersion: admission.SessionVersion})
}

func (s *Server) findAdmissionRetry(ctx context.Context, sess *store.Session, candidate store.SessionRun) (*store.SessionRun, error) {
	if candidate.RequestID == "" {
		return nil, nil
	}
	existing, err := s.store.GetSessionRunByRequestID(ctx, candidate.SessionID, candidate.RequestID)
	if errors.Is(err, store.ErrSessionRunNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	candidate.WorkDir, candidate.ProjectID, candidate.ClientID = sess.WorkDir, sess.ProjectID, sess.ClientID
	if candidate.Kind == "" {
		candidate.Kind = store.SessionRunKindMessage
	}
	hash, err := store.SessionRunRequestHash(candidate)
	if err != nil {
		return nil, err
	}
	if hash != existing.RequestHash {
		return nil, &store.SessionRunAdmissionConflict{SessionID: candidate.SessionID, RequestID: candidate.RequestID}
	}
	return existing, nil
}

func (s *Server) handleAbortSession(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}
	n, err := s.runs.abort(r.Context(), id, "")
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, api.AbortSessionResponse{SessionID: id, Aborted: n})
}

func (s *Server) handleListSessionRuns(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}
	runs, err := s.store.ListSessionRuns(r.Context(), id)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apiSessionRuns(runs))
}

func (s *Server) handleGetSessionRun(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id, runID := chi.URLParam(r, "id"), chi.URLParam(r, "runID")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}
	run, err := s.store.GetSessionRun(r.Context(), id, runID)
	if errors.Is(err, store.ErrSessionRunNotFound) {
		s.writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, apiSessionRun(*run))
}

func (s *Server) handleAbortSessionRun(w http.ResponseWriter, r *http.Request) {
	if s.Ephemeral() {
		s.ephemeralNotImplemented(w)
		return
	}
	id, runID := chi.URLParam(r, "id"), chi.URLParam(r, "runID")
	if _, ok := s.authorizeSessionForRequest(w, r, id); !ok {
		return
	}
	run, err := s.store.GetSessionRun(r.Context(), id, runID)
	if errors.Is(err, store.ErrSessionRunNotFound) {
		s.writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	switch run.Status {
	case store.SessionRunStatusQueued, store.SessionRunStatusAwaitingCompletion, store.SessionRunStatusAwaitingInput:
		transition, err := s.store.SettleSessionRun(r.Context(), store.SessionRunSettlement{ID: run.ID, ExpectedStatus: run.Status, Status: store.SessionRunStatusAborted, ErrorType: "cancelled", ErrorMessage: "run cancelled", EventData: map[string]any{"error_type": "cancelled", "error_message": "run cancelled"}})
		if errors.Is(err, store.ErrSessionRunTransitionConflict) {
			s.writeError(w, http.StatusConflict, err.Error())
			return
		}
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if transition.Changed {
			s.events.publish(transition.Event)
		}
		writeJSON(w, http.StatusOK, apiSessionRun(transition.Run))
		s.runs.wake(id)
	case store.SessionRunStatusRunning:
		n, err := s.runs.abort(r.Context(), id, runID)
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if n == 0 {
			s.writeError(w, http.StatusConflict, "run is not active on this server")
			return
		}
		run, err = s.store.GetSessionRun(r.Context(), id, runID)
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, apiSessionRun(*run))
	default:
		s.writeError(w, http.StatusConflict, "run is already terminal")
	}
}

// handleRun is POST /run. It constructs an in-memory session from an
// inline agent spec (ephemeral mode) or an existing agent_id (normal
// mode), runs one turn, and streams events back via SSE. No session is
// persisted.
func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	var req api.RunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.Message == "" {
		s.writeError(w, http.StatusBadRequest, "message is required")
		return
	}

	var storedAgent *store.Agent
	var pluginAgent bool
	if req.AgentID != "" {
		if s.Ephemeral() {
			s.writeError(w, http.StatusBadRequest, "agent_id is not supported in ephemeral mode; provide an inline agent spec")
			return
		}
		a, external, err := s.agentForRun(r, req.WorkingDirectory, req.AgentID)
		if err != nil {
			s.writeError(w, http.StatusNotFound, "agent not found: "+req.AgentID)
			return
		}
		storedAgent = a
		pluginAgent = external
	} else if req.Agent != nil {
		storedAgent = storeAgent(req.Agent)
	} else {
		s.writeError(w, http.StatusBadRequest, "agent or agent_id is required")
		return
	}

	storedAgent = s.agentWithRequestModel(storedAgent, req.ModelRef, req.ModelRoute)

	workDir, err := session.ResolveWorkDir(req.WorkingDirectory)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	sess := &store.Session{
		ID:      store.NewID("eph_"),
		Title:   "ephemeral",
		WorkDir: workDir,
	}
	if !s.Ephemeral() {
		sess.ClientID, err = s.resolveClientID(r)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	req.Message, err = s.preparePluginPrompt(r.Context(), sess, storedAgent.ID, "", req.Message)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_, _, err = s.resolveInstructions(storedAgent, workDir)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	skills, _, err := s.resolveSkills(storedAgent, workDir)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	runSession, err := s.buildSessionWithStore(r.Context(), storedAgent, sess, nil, "", nil, skills, &sessionDraft{PluginAgent: pluginAgent})
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if err := runSession.Close(cleanupCtx); err != nil {
			s.logger.Error("close ephemeral run session", "session_id", sess.ID, "error", err)
		}
	}()

	if req.OutputSchema != nil {
		runSession.SetOutputSchema(&models.OutputSchema{
			Name:   req.OutputSchema.Name,
			Schema: req.OutputSchema.Schema,
		})
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	done := s.trackInflight()
	defer done()
	go func() {
		select {
		case <-s.ShutdownCtx().Done():
			cancel()
		case <-ctx.Done():
		}
	}()

	stream, err := runSession.RunStream(ctx, req.Message)
	if err != nil {
		writeRunStreamError(w, flusher, err)
		return
	}

	for stream.Next() {
		event, err := canonicalRunStreamEvent(stream.Event(), w.Header().Get("X-Request-ID"))
		if err != nil {
			continue
		}
		data, err := json.Marshal(event)
		if err != nil {
			continue
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, data)
		flusher.Flush()
		if event.Type == api.RunStreamEventError {
			return
		}
	}

	if err := stream.Err(); err != nil {
		writeRunStreamError(w, flusher, err)
		return
	}

	result := stream.Result()
	doneEnvelope := api.RunStreamEvent{
		Type:    api.RunStreamEventDone,
		Version: session.EnvelopeVersion,
		Data:    api.RunDoneEventData{Usage: result.Usage, Steps: result.Steps},
	}
	doneData, _ := json.Marshal(doneEnvelope)
	fmt.Fprintf(w, "event: done\ndata: %s\n\n", doneData)
	flusher.Flush()
}

func canonicalRunStreamEvent(event session.StreamEvent, requestID string) (api.RunStreamEvent, error) {
	result := api.RunStreamEvent{Type: api.RunStreamEventType(event.Type), Version: event.Version}
	switch data := event.Data.(type) {
	case run.IterationStartEvent:
		result.Data = api.RunIterationStartEventData{Step: data.Step}
	case run.IterationEndEvent:
		result.Data = api.RunIterationEndEventData{Step: data.Step, Turn: apiRunTurn(data.Turn)}
	case run.MessageEvent:
		result.Data = api.RunMessageEventData{Step: data.Step, Message: data.Message}
	case run.ToolUseProposedEvent:
		result.Data = api.RunToolProposedEventData{Call: apiRunToolCall(data.Call)}
	case run.ToolUseAuthorizedEvent:
		result.Data = api.RunToolAuthorizedEventData{Call: apiRunToolCall(data.Call)}
	case run.ToolExecutionStartEvent:
		result.Data = api.RunToolStartEventData{Call: apiRunToolCall(data.Call)}
	case run.ToolExecutionProgressEvent:
		result.Data = api.RunToolProgressEventData{CallID: data.CallID, ToolUseID: data.ToolUseID, Name: data.Name, OutputDelta: data.OutputDelta, Metadata: data.Metadata}
	case run.ToolExecutionEndEvent:
		result.Data = api.RunToolEndEventData{Result: apiRunToolResult(data.Result)}
	case run.StreamPartEvent:
		part, err := models.MarshalStreamPart(data.Part)
		if err != nil {
			return api.RunStreamEvent{}, err
		}
		result.Data = api.RunStreamPartEventData{Step: data.Step, MessageID: data.MessageID, PartID: data.PartID, Revision: data.Revision, Part: part}
	case run.ContextTransformedEvent:
		result.Data = api.RunContextTransformedEventData{Step: data.Step, Phase: data.Phase, OriginalCount: data.OriginalCount, NewCount: data.NewCount, Head: data.Head}
	case map[string]string:
		message := data["error"]
		if message == "" {
			message = "run failed"
		}
		result.Data = api.RunErrorEventData{Code: api.ErrorCodeRunFailed, Message: message, RequestID: requestID}
	case map[string]any:
		if event.Type == string(api.RunStreamEventStructuredOutput) {
			result.Data = api.RunStructuredOutputEventData{
				Schema: stringValue(data["schema"]), RawJSON: stringValue(data["raw_json"]), Parsed: mapValue(data["parsed"]),
			}
		} else {
			result.Data = api.UnknownRunStreamEventData{Value: data}
		}
	default:
		result.Data = api.UnknownRunStreamEventData{Value: data}
	}
	return result, nil
}

func apiRunTurn(value run.Turn) api.RunTurn {
	results := make([]api.RunToolResult, len(value.Results))
	for i, result := range value.Results {
		results[i] = apiRunToolResult(result)
	}
	errorMessage := ""
	if value.Failure != nil {
		errorMessage = value.Failure.Error()
	}
	return api.RunTurn{
		Step: value.Step, ModelCallID: value.ModelCallID, Attempt: value.Attempt,
		ProviderRequestID: value.ProviderRequestID, Assistant: value.Assistant, Results: results,
		Usage: value.Usage, StartedAt: value.StartedAt, CompletedAt: value.CompletedAt,
		Trace: value.Trace, Error: errorMessage,
	}
}

func apiRunToolCall(value run.ToolCall) api.RunToolCall {
	return api.RunToolCall{
		CallID: value.ID, ToolUseID: value.ToolUseID, MessageID: value.MessageID, PartID: value.PartID,
		ModelCallID: value.ModelCallID, Step: value.Step, Ordinal: value.Ordinal,
		ProposedAt: formatEventTime(value.ProposedAt), AuthorizedAt: formatEventTime(value.AuthorizedAt), StartedAt: formatEventTime(value.StartedAt),
		Name: value.Name, Args: value.Args,
	}
}

func apiRunToolResult(value run.ToolResult) api.RunToolResult {
	return api.RunToolResult{
		CallID: value.CallID, ToolUseID: value.ToolUseID, Status: string(value.Status), Name: value.Name,
		Args: value.Args, Output: value.Output, Structured: value.Structured, Error: value.Error,
		ErrorType: value.ErrorType, Metadata: value.Metadata, IsError: value.IsError, Duration: int64(value.Duration),
	}
}

func stringValue(value any) string {
	result, _ := value.(string)
	return result
}

func mapValue(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func writeRunStreamError(w http.ResponseWriter, flusher http.Flusher, err error) {
	event := api.RunStreamEvent{
		Type:    api.RunStreamEventError,
		Version: session.EnvelopeVersion,
		Data: api.RunErrorEventData{
			Code: api.ErrorCodeRunFailed, Message: err.Error(), RequestID: w.Header().Get("X-Request-ID"),
		},
	}
	data, marshalErr := json.Marshal(event)
	if marshalErr == nil {
		_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", data)
		flusher.Flush()
	}
}

// buildSession assembles a session.Session from a stored agent and the
// stored session record. It instantiates the model via the providers
// registry, resolves the tool registry, and wires persistence directly
// via WithStore so the session loads its history from disk on Run and
// persists every new message back as it lands.
func (s *Server) buildSession(ctx context.Context, stored *store.Agent, sess *store.Session) (*session.Session, error) {
	return s.buildSessionWithStore(ctx, stored, sess, s.store, "", s.permissionRequests.prompter(sess.ID, ""), nil, nil)
}

func (s *Server) buildSessionWithSkills(ctx context.Context, stored *store.Agent, sess *store.Session, skills []skill.Skill) (*session.Session, error) {
	return s.buildSessionWithStore(ctx, stored, sess, s.store, "", s.permissionRequests.prompter(sess.ID, ""), skills, nil)
}

func (s *Server) buildSessionForRun(ctx context.Context, stored *store.Agent, sess *store.Session, runID string) (*session.Session, error) {
	return s.buildSessionWithStore(ctx, stored, sess, s.store, runID, s.permissionRequests.prompter(sess.ID, runID), nil, nil)
}

func (s *Server) buildSessionForRunWithSkills(ctx context.Context, stored *store.Agent, sess *store.Session, runID string, skills []skill.Skill) (*session.Session, error) {
	return s.buildSessionWithStore(ctx, stored, sess, s.store, runID, s.permissionRequests.prompter(sess.ID, runID), skills, nil)
}

func (s *Server) buildEphemeralSession(ctx context.Context, stored *store.Agent, sess *store.Session) (*session.Session, error) {
	return s.buildSessionWithStore(ctx, stored, sess, nil, "", nil, nil, nil)
}

func (s *Server) buildSessionWithStore(ctx context.Context, stored *store.Agent, sess *store.Session, st store.Store, runID string, prompter run.PermissionPrompter, skills []skill.Skill, draft *sessionDraft) (*session.Session, error) {
	executionScope, releaseScope, err := s.executionScope(ctx, sess.WorkDir)
	if err != nil {
		return nil, err
	}
	keepScope := false
	defer func() {
		if !keepScope {
			releaseScope()
		}
	}()
	providers := s.providers
	workDir := sess.WorkDir
	if executionScope != nil {
		providers = executionScope.Providers()
		workDir = executionScope.WorkDir()
	}
	external, err := s.acquirePlugins(ctx, executionScope, protocol.Identity{ClientID: sess.ClientID, SessionID: sess.ID, RunID: runID, AgentID: stored.ID, WorkDir: workDir})
	if err != nil {
		return nil, err
	}
	keepPlugins := false
	defer func() {
		if external != nil && !keepPlugins {
			_ = external.Close(context.Background())
		}
	}()
	if draft != nil && draft.PluginAgent && (external == nil || !external.HasTransforms()) {
		return nil, fmt.Errorf("agent %q is unavailable after plugin transforms", stored.ID)
	}
	if external != nil {
		providers, err = external.ProviderRegistry(ctx, providers)
		if err != nil {
			return nil, err
		}
		if external.HasTransforms() && runID == "" {
			stored, err = s.transformAgent(ctx, external, stored, draft != nil && draft.PluginAgent)
			if err != nil {
				return nil, err
			}
			skills, err = transformSkills(ctx, external, skills)
			if err != nil {
				return nil, err
			}
		}
	}

	if stored.ModelRef == "" {
		return nil, fmt.Errorf("model_ref is required when agent has no model_ref")
	}
	modelRef, modelInfo, client, err := s.buildModelClient(stored, providers)
	if err != nil {
		return nil, err
	}
	if external != nil {
		client = external.WrapHTTP(client)
	}

	logger := s.logger.With("session_id", sess.ID, "agent_id", stored.ID, "model_ref", modelRef.Ref())
	if runID != "" {
		logger = logger.With("run_id", runID)
	}
	if executionScope != nil {
		logger = logger.With("scope_id", executionScope.ID())
	}
	opts := []session.Option{
		session.WithID(sess.ID),
		session.WithClient(client),
		session.WithModelRef(modelRef, modelInfo),
		session.WithSystem(stored.Instructions),
		session.WithCurrentDate(false),
		session.WithWorkDir(workDir),
		session.WithToolLimits(4, s.runs.tools),
		session.WithPermissions(s.effectivePermissions(stored)),
		session.WithPermissionPrompter(prompter),
		session.WithLogger(logger),
		session.WithAgentID(stored.ID),
	}
	instructionSession := *sess
	instructionSession.WorkDir = workDir
	resolveInstructions, err := s.instructionResolver(ctx, st, &instructionSession, stored, skills)
	if err != nil {
		return nil, err
	}
	opts = append(opts, session.WithInstructionResolver(resolveInstructions))
	plugins := s.runtimePlugins()
	if external != nil && external.HasTransforms() {
		references, err := s.transformReferences(ctx, external)
		if err != nil {
			return nil, err
		}
		for i, p := range plugins {
			if p.Name() == "orientation" {
				plugins[i] = orientation.New(orientation.Config{References: references})
			}
		}
	}
	if st != nil {
		opts = append(opts, session.WithStore(st))
	}
	if runID != "" {
		opts = append(opts, session.WithRunID(runID))
		admitted, err := st.GetSessionRun(ctx, sess.ID, runID)
		if err != nil {
			return nil, err
		}
		opts = append(opts, session.WithCompletionEventSink(s.events.publish))
		opts = append(opts, session.WithQuestionEventSink(s.events.publish))
		questions, err := st.ListQuestions(ctx, sess.ID)
		if err != nil {
			return nil, err
		}
		hasQuestions := false
		for _, q := range questions {
			if q.RunID == runID {
				hasQuestions = true
				break
			}
		}
		if admitted.RecoveryAttempts > 0 || len(admitted.Completions) > 0 || hasQuestions {
			opts = append(opts, session.WithRunRecovery())
		}
	}
	var tools []tool.Tool
	if external != nil {
		catalog, release, captureErr := executionScope.TransformedTools(ctx, external)
		if captureErr != nil {
			return nil, captureErr
		}
		defer func() {
			if !keepPlugins {
				_ = release(context.Background())
			}
		}()
		opts = append(opts, session.WithCleanup(release))
		for _, name := range stored.Tools {
			t, lookupErr := catalog.Get(name)
			if lookupErr != nil {
				return nil, lookupErr
			}
			tools = append(tools, t)
		}
	} else {
		tools, err = s.resolveTools(executionScope, stored.Tools)
	}
	if err != nil {
		return nil, err
	}
	if external != nil {
		plugins = append(plugins, external.Plugins()...)
		opts = append(opts, session.WithCleanup(external.Close))
	}
	for i := 0; i < len(tools); i++ {
		if tools[i].Name() != "question" {
			continue
		}
		if st == nil || runID == "" {
			tools = append(tools[:i], tools[i+1:]...)
			i--
		} else {
			tools[i] = session.QuestionTool(st, s.events.publish)
		}
	}
	if len(skills) > 0 {
		tools = append(tools, skill.Tool(skills))
	}
	for _, t := range tools {
		if tool.IsDirectoryScoped(t) && workDir == "" {
			return nil, fmt.Errorf("session cannot start: tool %q requires a working directory, but session has none", t.Name())
		}
	}
	if len(tools) > 0 {
		opts = append(opts, session.WithTools(tools...))
	}
	opts = append(opts, session.WithPlugin(plugins...))
	if len(stored.OutputSchema) > 0 {
		opts = append(opts, session.WithOutputSchema(&models.OutputSchema{
			Name:   stored.ID,
			Schema: stored.OutputSchema,
			Strict: true,
		}))
	}
	opts = append(opts, session.WithCleanup(func(context.Context) error {
		releaseScope()
		return nil
	}))

	keepScope = true
	keepPlugins = true
	if draft != nil {
		draft.Agent, draft.Skills = *stored, skills
	}
	return session.New(opts...), nil
}

func (s *Server) effectivePermissions(agent *store.Agent) permission.Ruleset {
	if agent == nil {
		return s.permissions
	}
	return permission.Merge(
		agent.Permissions,
		s.permissions,
		s.agentPermissions[agent.Name],
		s.agentPermissions[agent.ID],
	)
}

// buildModelClient resolves a model ref and returns a route-backed model client.
func (s *Server) buildModelClient(stored *store.Agent, providers *provider.Registry) (models.ModelRef, models.ModelInfo, models.Client, error) {
	ref, ok := models.ParseModelRef(stored.ModelRef)
	if !ok {
		return models.ModelRef{}, models.ModelInfo{}, nil, fmt.Errorf("invalid model_ref: %s", stored.ModelRef)
	}
	info, err := s.resolveModelInfo(providers.Catalog(), ref, stored.Options)
	if err != nil {
		return models.ModelRef{}, models.ModelInfo{}, nil, err
	}
	ref = modelRefWithInfo(ref, info)
	var auth *store.Auth
	if s.store != nil {
		var err error
		auth, err = s.store.GetAuth()
		if err != nil {
			return models.ModelRef{}, models.ModelInfo{}, nil, fmt.Errorf("failed to load auth: %w", err)
		}
	} else {
		auth = &store.Auth{Providers: make(map[string]store.AuthCredential)}
	}
	credentials := map[string]provider.Credential{}
	for id, cred := range auth.Providers {
		credentials[id] = provider.Credential{
			Type: cred.Type, Key: cred.Key, Access: cred.Access, Refresh: cred.Refresh,
			ExpiresAt: cred.ExpiresAt, AccountID: cred.AccountID,
		}
	}
	return ref, info, providers.NewClientWithCredentials(credentials, s.refreshProviderCredential), nil
}

func (s *Server) resolveModelInfo(modelCatalog *catalog.Catalog, ref models.ModelRef, options map[string]any) (models.ModelInfo, error) {
	if modelCatalog.Excluded(ref.Provider, ref.ID) {
		return models.ModelInfo{}, fmt.Errorf("model is unavailable after plugin transforms: %s", ref.Ref())
	}
	if info, ok := modelCatalog.Get(ref.Provider, ref.ID); ok {
		if ref.Variant != "" {
			if _, exists := info.Variant(ref.Variant); !exists {
				return models.ModelInfo{}, fmt.Errorf("variant unavailable for %s/%s: %s", ref.Provider, ref.ID, ref.Variant)
			}
		}
		return info, nil
	}
	info, ok, err := modelRouteFromOptions(options)
	if err != nil {
		return models.ModelInfo{}, err
	}
	if !ok {
		return models.ModelInfo{}, fmt.Errorf("unknown model: %s; provide model_route.api and model_route.base_url for custom models", ref.Ref())
	}
	if info.Provider == "" {
		info.Provider = ref.Provider
	}
	if info.ID == "" {
		info.ID = ref.ID
	}
	if info.Provider != ref.Provider || info.ID != ref.ID {
		return models.ModelInfo{}, fmt.Errorf("model_route %s/%s does not match model_ref %s", info.Provider, info.ID, ref.Ref())
	}
	if info.API == "" || info.BaseURL == "" {
		return models.ModelInfo{}, fmt.Errorf("model_route for %s requires api and base_url", ref.Ref())
	}
	return info, nil
}

func modelRouteFromOptions(options map[string]any) (models.ModelInfo, bool, error) {
	raw, ok := options[agentOptionModelRoute]
	if !ok || raw == nil {
		return models.ModelInfo{}, false, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return models.ModelInfo{}, false, fmt.Errorf("invalid model_route: %w", err)
	}
	var info models.ModelInfo
	if err := json.Unmarshal(b, &info); err != nil {
		return models.ModelInfo{}, false, fmt.Errorf("invalid model_route: %w", err)
	}
	return info, true, nil
}

func modelRefWithInfo(ref models.ModelRef, info models.ModelInfo) models.ModelRef {
	ref.API = info.API
	ref.BaseURL = info.BaseURL
	ref.Env = info.Env
	ref.ContextWindow = info.ContextWindow
	ref.MaxOutput = info.MaxOutput
	ref.Capabilities = info.Capabilities
	return ref
}

func (s *Server) agentWithRequestModel(stored *store.Agent, modelRef string, route *models.ModelInfo) *store.Agent {
	if modelRef == "" && route == nil {
		return stored
	}
	cp := *stored
	if modelRef != "" {
		cp.ModelRef = modelRef
	}
	if stored.Options != nil {
		cp.Options = map[string]any{}
		for k, v := range stored.Options {
			cp.Options[k] = v
		}
	}
	setAgentModelRoute(&cp, route)
	return &cp
}

// resolveTools maps stored names to one validated live catalog. A configured
// tool becoming unavailable is an explicit session construction error.
func (s *Server) resolveTools(scope *execution.Scope, toolNames []string, captured ...[]tool.Tool) ([]tool.Tool, error) {
	var registry *tool.Registry
	var err error
	if scope != nil {
		if len(captured) > 0 {
			registry, err = scope.ToolCatalogWith(captured[0])
		} else {
			registry, err = scope.ToolCatalog()
		}
	} else {
		registry, _, err = s.toolCatalog(nil)
	}
	if err != nil {
		return nil, err
	}
	tools := make([]tool.Tool, 0, len(toolNames))
	seen := make(map[string]struct{}, len(toolNames))
	for _, name := range toolNames {
		if _, exists := seen[name]; exists {
			return nil, fmt.Errorf("agent tool %q is configured more than once", name)
		}
		seen[name] = struct{}{}
		t, err := registry.Get(name)
		if err != nil {
			return nil, fmt.Errorf("agent tool %q is unavailable: %w", name, err)
		}
		tools = append(tools, t)
	}
	return tools, nil
}
