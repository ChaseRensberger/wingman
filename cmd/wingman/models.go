package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/chaserensberger/wingman/models"
	"github.com/chaserensberger/wingman/models/catalog"
)

func jsonFlag() cli.Flag {
	return &cli.BoolFlag{Name: "json", Usage: "Print JSON"}
}

func directoryFlag() cli.Flag {
	return &cli.StringFlag{Name: "directory", Aliases: []string{"C"}, Usage: "Project directory for discovery"}
}

func discoveryQuery(cmd *cli.Command) (string, error) {
	dir, err := filepath.Abs(cmd.String("directory"))
	if err != nil {
		return "", err
	}
	return "?working_directory=" + url.QueryEscape(dir), nil
}

func modelsCommand() *cli.Command {
	return &cli.Command{Name: "models", Usage: "List model references or inspect a model", ArgsUsage: "[provider] | inspect <provider/model>",
		Flags:  []cli.Flag{jsonFlag(), directoryFlag(), &cli.BoolFlag{Name: "available", Usage: "Only show providers with credentials or authentication disabled"}},
		Action: runModels}
}

type modelSummary struct {
	Ref           string                   `json:"ref"`
	ContextWindow int                      `json:"context_window"`
	MaxOutput     int                      `json:"max_output"`
	Capabilities  models.ModelCapabilities `json:"capabilities"`
	Variants      []string                 `json:"variants,omitempty"`
}

func runModels(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	inspect := args.First() == "inspect"
	if inspect && args.Len() != 2 || !inspect && args.Len() > 1 {
		return fmt.Errorf("usage: wingman models %s", cmd.ArgsUsage)
	}
	query, err := discoveryQuery(cmd)
	if err != nil {
		return err
	}
	daemon, err := discoverManagedDaemon(ctx)
	if err != nil {
		return err
	}
	var result struct {
		Routes []catalog.RouteInfo `json:"routes"`
	}
	if err := daemon.DoJSON(ctx, "GET", "/catalog"+query, nil, &result); err != nil {
		return err
	}
	available := map[string]bool{}
	if cmd.Bool("available") {
		providers, err := fetchProviders(ctx, daemon, query)
		if err != nil {
			return err
		}
		for _, p := range providers {
			available[p.ID] = p.Auth.Configured || p.Auth.Source == "disabled"
		}
	}
	out := commandWriter(cmd)
	refs := make([]string, 0, len(result.Routes))
	found := false
	for _, route := range result.Routes {
		ref := route.Provider + "/" + route.ID
		if inspect && ref != args.Get(1) || !inspect && args.Present() && route.Provider != args.First() {
			continue
		}
		found = true
		if cmd.Bool("available") && !available[route.Provider] {
			continue
		}
		if inspect {
			item := modelSummary{Ref: ref, ContextWindow: route.ContextWindow, MaxOutput: route.MaxOutput, Capabilities: route.Capabilities}
			for _, variant := range route.Variants {
				item.Variants = append(item.Variants, variant.ID)
			}
			if cmd.Bool("json") {
				return json.NewEncoder(out).Encode(item)
			}
			c := item.Capabilities
			_, err = fmt.Fprintf(out, "%s\nContext window: %d\nMax output: %d\nTools: %t\nImages: %t\nReasoning: %t\nStructured output: %t\n", ref, item.ContextWindow, item.MaxOutput, c.Tools, c.Images, c.Reasoning, c.StructuredOutput)
			if err == nil && len(item.Variants) > 0 {
				_, err = fmt.Fprintln(out, "Variants:", strings.Join(item.Variants, ", "))
			}
			return err
		}
		refs = append(refs, ref)
	}
	if inspect {
		return fmt.Errorf("model not found or unavailable: %s", args.Get(1))
	}
	if args.Present() && !found {
		return fmt.Errorf("no models for provider %q", args.First())
	}
	sort.Strings(refs)
	if cmd.Bool("json") {
		return json.NewEncoder(out).Encode(refs)
	}
	for _, ref := range refs {
		if _, err := fmt.Fprintln(out, ref); err != nil {
			return err
		}
	}
	return nil
}
