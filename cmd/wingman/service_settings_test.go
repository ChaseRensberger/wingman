package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/internal/daemonstate"
)

func serviceCLI(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := newCommand(daemonconfig.Config{})
	cmd.Writer, cmd.ErrWriter, cmd.Reader = &out, &out, strings.NewReader(input)
	err := cmd.Run(t.Context(), append([]string{"wingman", "service"}, args...))
	return out.String(), err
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
