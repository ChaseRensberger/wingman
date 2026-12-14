package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/internal/daemonstate"
)

func TestOfflineDiagnostics(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("SUDO_USER", "")
	path := filepath.Join(dir, "wingman", "wingman.json")
	settings, err := daemonstate.UpdateServiceConfig(func(c *daemonstate.ServiceConfig) error {
		port := "5151"
		c.Port = &port
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		t.Helper()
		var out bytes.Buffer
		cmd := newCommand(daemonconfig.Default())
		cmd.Writer = &out
		err := cmd.Run(t.Context(), append([]string{"wingman"}, args...))
		if strings.Contains(out.String(), settings.Password) || strings.Contains(out.String(), "private-token") {
			t.Fatal("diagnostics exposed a credential")
		}
		return out.String(), err
	}
	config := `{"server":{"port":4000},"mcp":{"example":{"type":"remote","url":"https://example.org","headers":{"Authorization":"private-token"}}}}`
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := run("debug", "config", "--json")
	if err != nil || !strings.Contains(out, `"port":5151`) || !strings.Contains(out, `"example"`) {
		t.Fatalf("saved config: %s, %v", out, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = run("debug", "paths", "--json")
	if err != nil || !strings.Contains(out, path) {
		t.Fatalf("paths with malformed config: %s, %v", out, err)
	}
	out, err = run("doctor", "--json")
	var report struct {
		Healthy bool          `json:"healthy"`
		Checks  []doctorCheck `json:"checks"`
	}
	if err == nil || json.Unmarshal([]byte(out), &report) != nil || report.Healthy {
		t.Fatalf("doctor: %s, %v", out, err)
	}
	failures := map[string]bool{}
	for _, check := range report.Checks {
		if check.Status == "error" {
			failures[check.Name] = true
		}
	}
	if !failures["config"] || !failures["daemon"] {
		t.Fatalf("missing diagnostic: %s", out)
	}
}
