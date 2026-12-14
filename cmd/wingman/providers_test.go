package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/internal/daemonstate"
)

func TestProviderOAuthCancellation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	credentials, err := daemonstate.EnsureServiceConfig()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cancelled := make(chan struct{}, 1)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, ok := r.BasicAuth(); !ok || user != credentials.Username || password != credentials.Password {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /ready":
			fmt.Fprintf(w, `{"ready":true,"instance_id":"ins_test","version":%q}`, version)
		case "GET /provider":
			fmt.Fprint(w, `[{"id":"openai","auth_types":[{"type":"oauth"},{"type":"api_key"}]}]`)
		case "POST /provider/openai/oauth/authorize":
			var request struct {
				Method string `json:"method"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Method != "device" {
				t.Error("expected device authorization")
			}
			w.WriteHeader(http.StatusAccepted)
			fmt.Fprint(w, `{"id":"attempt","status":"pending","url":"https://example.com/device","instructions":"Enter code: EXAMPLE"}`)
		case "GET /provider/openai/oauth/attempt":
			cancel()
			<-r.Context().Done()
		case "DELETE /provider/openai/oauth/attempt":
			cancelled <- struct{}{}
			fmt.Fprint(w, `{"status":"cancelled"}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer host.Close()
	stateDir, err := daemonstate.DefaultDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := daemonstate.New(stateDir).WriteRegistration(daemonstate.Registration{InstanceID: "ins_test", Version: version, URL: host.URL, PID: os.Getpid(), CreatedAt: time.Now().Format(time.RFC3339Nano)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := newCommand(daemonconfig.Default())
	cmd.Writer = &out
	err = cmd.Run(ctx, []string{"wingman", "auth", "login", "openai", "--method", "device"})
	if !errors.Is(err, context.Canceled) || !strings.Contains(out.String(), "Enter code: EXAMPLE") || len(cancelled) != 1 {
		t.Fatalf("expected instructions and cancellation: output=%q, err=%v, cancellations=%d", out.String(), err, len(cancelled))
	}
}

func TestMCPConfigEdits(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("SUDO_USER", "")
	path := filepath.Join(dir, "wingman", "wingman.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := `{"server":{"port":7777},"mcp":{"existing":{"type":"remote","url":"https://example.org","headers":{"X-Test":"keep"}}}}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) error {
		cmd := newCommand(daemonconfig.Default())
		cmd.Writer = &bytes.Buffer{}
		return cmd.Run(t.Context(), append([]string{"wingman", "mcp"}, args...))
	}
	if run("add", "existing", "--url", "https://example.com") == nil || run("add", "bad", "--url", "not-a-url") == nil {
		t.Fatal("invalid edit succeeded")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != original {
		t.Fatal("failed edit changed wingman.json")
	}
	if err := run("add", "local", "--", "tool", "--flag", "two words"); err != nil {
		t.Fatal(err)
	}
	cfg, err := daemonconfig.Load(path)
	if err != nil || !slices.Equal(cfg.MCP["local"].Command, []string{"tool", "--flag", "two words"}) {
		t.Fatalf("local command not preserved: %v", err)
	}
	if err := run("remove", "local"); err != nil {
		t.Fatal(err)
	}
	cfg, err = daemonconfig.Load(path)
	if err != nil || cfg.Server.Port != 7777 || len(cfg.MCP) != 1 || cfg.MCP["existing"].Headers["X-Test"] != "keep" {
		t.Fatalf("unrelated settings changed: %v", err)
	}
}
