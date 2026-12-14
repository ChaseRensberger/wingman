package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/internal/daemonstate"
	"github.com/urfave/cli/v3"
)

func serviceCLI(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := newCommand(daemonconfig.Default())
	cmd.Writer, cmd.ErrWriter, cmd.Reader = &out, &out, strings.NewReader(input)
	err := cmd.Run(t.Context(), append([]string{"wingman", "service"}, args...))
	return out.String(), err
}

func TestServiceOverrides(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := func(args ...string) string {
		t.Helper()
		out, err := serviceCLI(t, "", args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	if run("get", "port") != "2424" {
		t.Fatal("missing default port")
	}
	for key, value := range map[string]string{"host": "::1", "port": "4567", "log-level": "debug", "log-format": "text"} {
		run("set", key, value)
		if got := run("get", key); got != value {
			t.Fatalf("%s: got %q, want %q", key, got, value)
		}
	}
	before := run("get")
	for _, args := range [][]string{{"host", "http://localhost"}, {"port", "65536"}, {"port", "0"}, {"port", "test"}, {"log-level", "verbose"}, {"log-format", "xml"}} {
		if _, err := serviceCLI(t, "", "set", args[0], args[1]); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	if run("get") != before {
		t.Fatal("invalid changes modified the settings")
	}
	run("unset", "port")
	base := daemonconfig.Default().Server
	base.Port = 9876
	legacy := map[string]string{"host": "0.0.0.0", "port": "2424", "log-level": "info", "log-format": "json"}
	settings, err := prepareServiceSettings(legacy, true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := serviceServer(base, settings)
	if err != nil || got.Host != "::1" || got.Port != base.Port || got.LogLevel != "debug" || got.LogFormat != "text" {
		t.Fatalf("legacy flags overrode settings: %+v, %v", got, err)
	}
}

func TestServiceStartPersistsOnlyExplicitFlags(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	initial, err := prepareServiceSettings(map[string]string{"host": "127.0.0.2", "port": "2345"}, true)
	if err != nil {
		t.Fatal(err)
	}
	cmd := newCommand(daemonconfig.Default())
	start := cmd.Command("service").Command("start")
	start.Action = func(_ context.Context, cmd *cli.Command) error {
		options := serviceOptionsFromCommand(cmd)
		args := strings.Join(serveArgsForOptions("wingman", options, "/state"), " ")
		if strings.Contains(args, "--host") || strings.Contains(args, "--port") || strings.Contains(args, "--log-") {
			t.Fatalf("unit pins settings: %s", args)
		}
		_, err := prepareServiceSettings(options.Settings, false)
		return err
	}
	if err := cmd.Run(t.Context(), []string{"wingman", "service", "start", "--port", "4567"}); err != nil {
		t.Fatal(err)
	}
	saved, err := prepareServiceSettings(nil, true)
	if err != nil {
		t.Fatal(err)
	}
	base := daemonconfig.Default().Server
	base.LogFormat = "text"
	got, err := serviceServer(base, saved)
	if err != nil || got.Host != "127.0.0.2" || got.Port != 4567 || got.LogFormat != "text" || saved.Password != initial.Password {
		t.Fatalf("unexpected managed settings: %+v, %v", got, err)
	}
}

func TestServiceCredentialLifecycle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	run := func(input string, args ...string) string {
		t.Helper()
		out, err := serviceCLI(t, input, args...)
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, out)
		}
		return out
	}
	password := "a'b\"c$HOME\\`test` #"
	run("", "set", "username", "operator")
	out := run(password+"\r\n", "set", "password", "--stdin")
	out += run("", "get")
	if strings.Contains(out, password) || !strings.Contains(out, "operator") || !strings.Contains(out, "[redacted]") {
		t.Fatalf("unexpected output: %s", out)
	}
	path, err := daemonstate.ServiceConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command("sh", "-c", `. "$1"; printf '%s' "$WINGMAN_PASSWORD"`, "test", path).Output()
	if err != nil || string(got) != password {
		t.Fatalf("launchd environment: %q, %v", got, err)
	}
	for _, invalid := range []string{"", "line\nbreak", "nul\x00byte", " trailing ", strings.Repeat("x", 4097)} {
		if _, err := serviceCLI(t, invalid, "set", "password", "--stdin"); err == nil {
			t.Fatal("accepted invalid password")
		}
	}
	if run("", "get", "password") != password+"\n" {
		t.Fatal("password lost after failed update")
	}
	run("", "unset", "password")
	if got := run("", "get", "password"); got == password+"\n" || len(got) < 32 || run("", "get", "username") != "operator\n" {
		t.Fatal("rotation failed")
	}
	run("", "unset", "username")
	if run("", "get", "username") != "wingman\n" {
		t.Fatal("default username not restored")
	}
}

func TestServiceOfflineInspection(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	if out, err := serviceCLI(t, "", "status", "--json"); err != nil || out != "{\"status\":\"missing\"}\n" {
		t.Fatalf("status: %q, %v", out, err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "wingman"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wingman", "wingman.log"), []byte("old\nnew\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := serviceCLI(t, "", "logs", "-n", "1"); err != nil || out != "new\n" {
		t.Fatalf("logs: %q, %v", out, err)
	}
}
