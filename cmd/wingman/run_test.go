package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chaserensberger/wingman/api"
	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/internal/daemonstate"
	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/question"
	"github.com/chaserensberger/wingman/server"
	"github.com/chaserensberger/wingman/store"
)

func TestRunAndSessionCLI(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	t.Chdir(dir)
	credentials, err := daemonstate.EnsureServiceConfig()
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		n := calls.Add(1)
		if n == 1 && (!bytes.Contains(body, []byte("piped input")) || !bytes.Contains(body, []byte("file input"))) {
			t.Error("prompt omitted input")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"content\":\"answer %d\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", n)
	}))
	defer model.Close()
	db, err := store.NewSQLiteStore(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := store.Agent{ID: "agt_local", Name: "Local", ModelRef: "test/model", Options: map[string]any{"model_route": models.ModelInfo{Provider: "test", ID: "model", API: models.APIOpenAICompatible, BaseURL: model.URL}}}
	if err := db.CreateAgent(&a); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	daemon := server.New(server.Config{Store: db, Username: credentials.Username, Password: credentials.Password, InstanceID: "ins_test", Version: version})
	if err := daemon.Start(ctx); err != nil {
		t.Fatal(err)
	}
	host := httptest.NewServer(daemon)
	defer host.Close()
	defer daemon.Close(context.Background())
	state, err := daemonstate.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := daemonstate.New(state).WriteRegistration(daemonstate.Registration{InstanceID: "ins_test", Version: version, URL: host.URL, PID: os.Getpid(), CreatedAt: time.Now().Format(time.RFC3339Nano)}); err != nil {
		t.Fatal(err)
	}
	run := func(input string, args ...string) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		cmd := newCommand(daemonconfig.Default())
		cmd.Writer, cmd.ErrWriter, cmd.Reader = &out, &diagnostics, strings.NewReader(input)
		if err := cmd.Run(ctx, append([]string{"wingman"}, args...)); err != nil {
			t.Fatalf("%v: %v (%s)", args, err, diagnostics.String())
		}
		return strings.TrimSpace(out.String())
	}
	if err := os.WriteFile("example.txt", []byte("file input"), 0600); err != nil {
		t.Fatal(err)
	}
	raw := run("piped input", "run", "summarize", "-a", "local", "-f", "example.txt", "--title", "First", "--format", "json")
	var result runOutput
	if err := json.Unmarshal([]byte(raw), &result); err != nil || result.SessionID == "" || result.RunID == "" || result.Text != "answer 1" {
		t.Fatalf("run output: %q (%v)", raw, err)
	}
	id := result.SessionID
	if got := run("", "run", "--continue", "more"); got != "answer 2" {
		t.Fatalf("continued run replayed old output: %q", got)
	}
	if got := run("", "run", "--ephemeral", "--agent", a.ID, "hello"); got != "answer 3" {
		t.Fatalf("ephemeral: %q", got)
	}
	var sessions []api.Session
	if err := json.Unmarshal([]byte(run("", "session", "list", "--json")), &sessions); err != nil || len(sessions) != 1 || sessions[0].ID != id {
		t.Fatalf("sessions: %+v %v", sessions, err)
	}
	run("", "session", "rename", id, "Renamed")
	transcript := run("", "session", "get", id)
	if !strings.Contains(transcript, "Renamed") || !strings.Contains(transcript, "answer 2") {
		t.Fatalf("unexpected transcript: %s", transcript)
	}
	if events := run("", "session", "events", id); !strings.Contains(events, "session.run.completed") {
		t.Fatal("missing completed event")
	}
	other := run("", "session", "create")
	if _, err := db.CreatePermissionRequest(ctx, store.PermissionRequest{SessionID: other, Action: "read", Resources: []string{"example.txt"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateQuestion(ctx, question.Question{SessionID: other, Questions: []question.Prompt{{Header: "Topic", Question: "Which topic?"}}}); err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]string{"permission": "example.txt", "question": "Which topic?"} {
		all := run("", kind, "list", "--pending", "--json")
		if !json.Valid([]byte(all)) || !strings.Contains(all, other) || !strings.Contains(all, want) {
			t.Fatalf("unexpected %s list: %s", kind, all)
		}
		if got := run("", kind, "list", "-s", id, "--json"); got != "[]" {
			t.Fatalf("%s crossed sessions: %s", kind, got)
		}
	}
	run("", "session", "delete", id)
}
