package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/urfave/cli/v3"
)

type providerSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Auth struct {
		Configured bool   `json:"configured"`
		Source     string `json:"source"`
		Env        string `json:"env,omitempty"`
	} `json:"auth"`
	Methods []struct {
		Type string `json:"type"`
	} `json:"auth_types"`
}

func fetchProviders(ctx context.Context, daemon managedDaemonAPI, query string) ([]providerSummary, error) {
	var providers []providerSummary
	if err := daemon.DoJSON(ctx, "GET", "/provider"+query, nil, &providers); err != nil {
		return nil, err
	}
	sort.Slice(providers, func(i, j int) bool { return providers[i].ID < providers[j].ID })
	return providers, nil
}

func authCommand() *cli.Command {
	return &cli.Command{Name: "auth", Usage: "Manage provider credentials", Commands: []*cli.Command{
		{Name: "list", Usage: "Show providers and credential sources", Flags: []cli.Flag{jsonFlag()}, Action: manageAuth},
		{Name: "status", Usage: "Show a provider's authentication status", ArgsUsage: "<provider>", Flags: []cli.Flag{jsonFlag()}, Action: manageAuth},
		{Name: "login", Usage: "Connect a provider", ArgsUsage: "<provider>", Flags: []cli.Flag{
			&cli.StringFlag{Name: "method", Usage: "api-key, browser, or device (defaults to browser for OpenAI)"},
			&cli.BoolFlag{Name: "stdin", Usage: "Read an API key from standard input"},
		}, Action: manageAuth},
		{Name: "logout", Usage: "Remove a stored credential", ArgsUsage: "<provider>", Action: manageAuth},
	}}
}

func manageAuth(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	if cmd.Name == "list" && args.Present() || cmd.Name != "list" && (args.Len() != 1 || args.First() == "") {
		return fmt.Errorf("usage: wingman auth %s %s", cmd.Name, cmd.ArgsUsage)
	}
	daemon, err := discoverManagedDaemon(ctx)
	if err != nil {
		return err
	}
	providers, err := fetchProviders(ctx, daemon, "")
	if err != nil {
		return err
	}
	id := args.First()
	if id != "" {
		i := sort.Search(len(providers), func(i int) bool { return providers[i].ID >= id })
		if i == len(providers) || providers[i].ID != id {
			return fmt.Errorf("unknown provider %q; run 'wingman auth list'", id)
		}
		providers = providers[i : i+1]
	}
	out := commandWriter(cmd)
	switch cmd.Name {
	case "login":
		if err := loginProvider(ctx, cmd, daemon, providers[0]); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Connected", id)
		return err
	case "logout":
		if err := daemon.DoJSON(ctx, "DELETE", "/provider/auth/"+url.PathEscape(id), nil, nil); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "Removed stored credentials for", id)
		return err
	}
	if cmd.Bool("json") {
		if id != "" {
			return json.NewEncoder(out).Encode(providers[0])
		}
		return json.NewEncoder(out).Encode(providers)
	}
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "PROVIDER\tSOURCE\tMETHODS")
	for _, p := range providers {
		methods := []string{}
		for _, m := range p.Methods {
			methods = append(methods, strings.ReplaceAll(m.Type, "_", "-"))
		}
		source := p.Auth.Source
		if p.Auth.Env != "" {
			source += " (" + p.Auth.Env + ")"
		}
		fmt.Fprintf(table, "%s\t%s\t%s\n", p.ID, source, strings.Join(methods, ", "))
	}
	return table.Flush()
}

func loginProvider(ctx context.Context, cmd *cli.Command, daemon managedDaemonAPI, p providerSummary) error {
	if p.Auth.Source == "disabled" {
		return fmt.Errorf("authentication is disabled for %s", p.ID)
	}
	var oauth, key bool
	for _, m := range p.Methods {
		switch m.Type {
		case "oauth":
			oauth = true
		case "api_key":
			key = true
		}
	}
	method := cmd.String("method")
	if method == "" {
		method = "api-key"
		if oauth && !cmd.Bool("stdin") {
			method = "browser"
		}
	}
	switch method {
	case "browser", "device":
		if cmd.Bool("stdin") {
			return errors.New("--stdin only accepts API keys")
		}
		if !oauth {
			return fmt.Errorf("%s does not support OAuth", p.ID)
		}
		return providerOAuth(ctx, cmd, daemon, p.ID, method)
	case "api-key":
		if !key {
			return fmt.Errorf("%s does not support API keys", p.ID)
		}
		secret, err := readSecret(cmd, "API key", false)
		if err != nil {
			return err
		}
		if secret == "" || strings.TrimSpace(secret) != secret || strings.ContainsAny(secret, "\r\n\x00") || !utf8.ValidString(secret) {
			return errors.New("expected one non-empty API key without surrounding whitespace")
		}
		body := setProvidersAuthRequest{Providers: map[string]providerAPIKeyCredential{p.ID: {Type: "api_key", Key: secret}}}
		return daemon.DoJSON(ctx, "PUT", "/provider/auth", body, nil)
	default:
		return errors.New("--method must be api-key, browser, or device")
	}
}

type oauthAttempt struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	URL          string `json:"url"`
	Instructions string `json:"instructions"`
	Error        string `json:"error"`
}

func providerOAuth(ctx context.Context, cmd *cli.Command, daemon managedDaemonAPI, id, method string) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	base := "/provider/" + url.PathEscape(id) + "/oauth/"
	var attempt oauthAttempt
	if err := daemon.DoJSON(ctx, "POST", base+"authorize", map[string]string{"method": method}, &attempt); err != nil {
		return err
	}
	if attempt.ID == "" {
		return errors.New("provider returned no authorization attempt ID")
	}
	path := base + url.PathEscape(attempt.ID)
	defer func() {
		if attempt.Status == "pending" {
			cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = daemon.DoJSON(cleanup, "DELETE", path, nil, nil)
		}
	}()
	if attempt.URL != "" {
		fmt.Fprintln(commandWriter(cmd), attempt.URL)
	}
	if attempt.Instructions != "" {
		fmt.Fprintln(commandWriter(cmd), attempt.Instructions)
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for attempt.Status == "pending" {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := daemon.DoJSON(ctx, "GET", path, nil, &attempt); err != nil {
				return err
			}
		}
	}
	if attempt.Status != "completed" {
		return fmt.Errorf("authorization %s: %s", attempt.Status, attempt.Error)
	}
	return nil
}
