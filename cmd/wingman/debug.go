package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/chaserensberger/wingman/api"
	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/internal/daemonstate"
	"github.com/chaserensberger/wingman/mcp"
)

func logsCommand() *cli.Command {
	return &cli.Command{Name: "logs", Usage: "Show recent managed daemon logs", Flags: []cli.Flag{
		&cli.IntFlag{Name: "lines", Aliases: []string{"n"}, Value: 100, Usage: "Number of recent lines"},
		&cli.BoolFlag{Name: "follow", Aliases: []string{"f"}, Usage: "Stream new entries"},
	}, Action: runServiceLogs}
}

func debugCommand() *cli.Command {
	return &cli.Command{Name: "debug", Usage: "Inspect configuration and runtime state", Commands: []*cli.Command{
		resourceCommand("paths", "Show configuration, database, and log paths", "", runDebug),
		resourceCommand("config", "Show saved server settings and configured resources without credentials", "", runDebug),
		resourceCommand("runtime", "Show run, event, and plugin counters", "", runDebug),
		resourceCommand("agents", "List project agents", "", manageAgent, directoryFlag()),
		resourceCommand("tools", "Show the project tool catalog", "", runDebug, directoryFlag()),
		resourceCommand("plugins", "Show bundled and native plugin status", "", runDebug),
		logsCommand(),
	}}
}

func debugPaths() (map[string]string, error) {
	path, err := daemonconfig.DefaultPath()
	if err != nil {
		return nil, err
	}
	service, err := daemonstate.ServiceConfigPath()
	if err != nil {
		return nil, err
	}
	state, err := managedStateDir()
	if err != nil {
		return nil, err
	}
	skills, err := skillInstallRoot(true)
	if err != nil {
		return nil, err
	}
	paths := map[string]string{"config": path, "service": service, "state": state, "logs": filepath.Join(state, "wingman.log"), "skills": skills}
	if cfg, err := loadConfig(); err == nil {
		paths["database"] = cfg.Server.DB
		paths["plugins"] = cfg.Plugins.DefaultDir
	}
	return paths, nil
}

func savedConfig() (daemonconfig.Config, error) {
	cfg, err := loadConfig()
	if err != nil {
		return cfg, err
	}
	settings, err := daemonstate.ReadServiceConfig()
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	cfg.Server, err = serviceServer(cfg.Server, settings)
	return cfg, err
}

func runDebug(ctx context.Context, cmd *cli.Command) error {
	out := json.NewEncoder(commandWriter(cmd))
	if !cmd.Bool("json") {
		out.SetIndent("", "  ")
	}
	switch cmd.Name {
	case "paths":
		paths, err := debugPaths()
		if err != nil {
			return err
		}
		return out.Encode(paths)
	case "config":
		cfg, err := savedConfig()
		if err != nil {
			return err
		}
		return out.Encode(map[string]any{
			"server": cfg.Server, "providers": slices.Sorted(maps.Keys(cfg.Provider)),
			"mcp": slices.Sorted(maps.Keys(cfg.MCP)), "plugin_dirs": cfg.Plugins.Dirs, "skill_dirs": cfg.Skills.Dirs,
		})
	}
	daemon, err := discoverManagedDaemon(ctx)
	if err != nil {
		return err
	}
	switch cmd.Name {
	case "runtime":
		var report api.DiagnosticsResponse
		if err := daemon.DoJSON(ctx, "GET", "/diagnostics", nil, &report); err != nil {
			return err
		}
		return out.Encode(report)
	case "tools":
		query, err := discoveryQuery(cmd)
		if err != nil {
			return err
		}
		var result struct {
			Tools []struct {
				Name   string `json:"name"`
				Source string `json:"source"`
				Plugin string `json:"plugin,omitempty"`
				Server string `json:"server,omitempty"`
				Status string `json:"status,omitempty"`
			} `json:"tools"`
		}
		if err := daemon.DoJSON(ctx, "GET", "/tools"+query, nil, &result); err != nil {
			return err
		}
		if cmd.Bool("json") {
			return out.Encode(result.Tools)
		}
		table := tabwriter.NewWriter(commandWriter(cmd), 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "NAME\tSOURCE\tPLUGIN\tSERVER\tSTATUS")
		for _, tool := range result.Tools {
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", tool.Name, tool.Source, tool.Plugin, tool.Server, tool.Status)
		}
		return table.Flush()
	case "plugins":
		var bundled api.PluginsResponse
		if err := daemon.DoJSON(ctx, "GET", "/plugins", nil, &bundled); err != nil {
			return err
		}
		var native json.RawMessage
		if err := daemon.DoJSON(ctx, "GET", "/rpc-plugins", nil, &native); err != nil {
			return err
		}
		return out.Encode(map[string]any{"bundled": bundled.Plugins, "native": native})
	}
	return errors.New("unknown debug command")
}

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func doctorCommand() *cli.Command {
	return &cli.Command{Name: "doctor", Usage: "Check local settings and daemon health", Flags: []cli.Flag{jsonFlag()}, Action: runDoctor}
}

func runDoctor(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return errors.New("usage: wingman doctor [--json]")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var checks []doctorCheck
	if _, err := savedConfig(); err != nil {
		checks = append(checks, doctorCheck{"config", "error", err.Error()})
	} else {
		checks = append(checks, doctorCheck{"config", "ok", "Local settings are valid"})
	}
	daemon, err := discoverManagedDaemon(ctx)
	if err != nil {
		checks = append(checks, doctorCheck{"daemon", "error", err.Error()})
	} else {
		checks = append(checks, doctorCheck{"daemon", "ok", "Authenticated and ready at " + daemon.URL()})
		checks = append(checks, checkRuntime(ctx, daemon)...)
	}
	healthy := true
	for _, check := range checks {
		if check.Status == "error" {
			healthy = false
		}
	}
	out := commandWriter(cmd)
	if cmd.Bool("json") {
		if err := json.NewEncoder(out).Encode(map[string]any{"version": version, "healthy": healthy, "checks": checks}); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(out, "Wingman", version)
		table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		for _, check := range checks {
			fmt.Fprintf(table, "%s\t%s\t%s\n", check.Status, check.Name, check.Detail)
		}
		if err := table.Flush(); err != nil {
			return err
		}
	}
	if !healthy {
		return errors.New("Wingman health check failed")
	}
	return nil
}

func checkRuntime(ctx context.Context, daemon managedDaemonAPI) []doctorCheck {
	var checks []doctorCheck
	var stats api.DiagnosticsResponse
	if err := daemon.DoJSON(ctx, "GET", "/diagnostics", nil, &stats); err != nil {
		checks = append(checks, doctorCheck{"runtime", "error", err.Error()})
	} else {
		checks = append(checks, doctorCheck{"runs", "ok", fmt.Sprintf("%d active, %d queued", stats.ActiveRuns, stats.QueuedRuns)})
		status := "ok"
		if stats.PluginsFailed+stats.PluginsDegraded+stats.PluginLoadErrors > 0 {
			status = "warn"
		}
		checks = append(checks, doctorCheck{"plugins", status, fmt.Sprintf("%d running, %d degraded, %d failed, %d load errors", stats.PluginsRunning, stats.PluginsDegraded, stats.PluginsFailed, stats.PluginLoadErrors)})
	}
	providers, err := fetchProviders(ctx, daemon, "")
	if err != nil {
		checks = append(checks, doctorCheck{"providers", "error", err.Error()})
	} else {
		count := 0
		for _, p := range providers {
			if p.Auth.Configured || p.Auth.Source == "disabled" {
				count++
			}
		}
		if count == 0 {
			checks = append(checks, doctorCheck{"providers", "warn", "No configured providers; run 'wingman auth list'"})
		} else {
			checks = append(checks, doctorCheck{"providers", "ok", fmt.Sprintf("%d configured", count)})
		}
	}
	var result struct {
		Servers []mcp.Status `json:"servers"`
	}
	if err := daemon.DoJSON(ctx, "GET", "/mcp", nil, &result); err != nil {
		checks = append(checks, doctorCheck{"mcp", "error", err.Error()})
	} else {
		var failed []string
		for _, s := range result.Servers {
			if s.Status == "failed" {
				failed = append(failed, s.Name)
			}
		}
		if len(failed) > 0 {
			checks = append(checks, doctorCheck{"mcp", "warn", "Failed: " + strings.Join(failed, ", ") + "; run 'wingman mcp inspect <name>'"})
		} else {
			checks = append(checks, doctorCheck{"mcp", "ok", fmt.Sprintf("%d configured", len(result.Servers))})
		}
	}
	return checks
}
