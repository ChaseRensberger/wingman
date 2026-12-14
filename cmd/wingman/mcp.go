package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v3"

	daemonconfig "github.com/chaserensberger/wingman/internal/config"
	"github.com/chaserensberger/wingman/mcp"
)

func mcpCommand() *cli.Command {
	return &cli.Command{Name: "mcp", Usage: "Manage Model Context Protocol servers", Commands: []*cli.Command{
		{Name: "list", Usage: "List runtime connections", Flags: []cli.Flag{jsonFlag(), directoryFlag()}, Action: manageMCP},
		{Name: "inspect", Usage: "Show server status and tools", ArgsUsage: "<name>", Flags: []cli.Flag{jsonFlag(), directoryFlag()}, Action: manageMCP},
		{Name: "connect", Usage: "Connect a server in the default scope", ArgsUsage: "<name>", Flags: []cli.Flag{jsonFlag()}, Action: manageMCP},
		{Name: "disconnect", Usage: "Disconnect a server in the default scope", ArgsUsage: "<name>", Flags: []cli.Flag{jsonFlag()}, Action: manageMCP},
		{Name: "add", Usage: "Save a remote or local server in wingman.json", ArgsUsage: "<name> --url <url> | <name> -- <command> [args...]", Flags: []cli.Flag{
			&cli.StringFlag{Name: "url", Usage: "Remote HTTP endpoint"},
		}, Action: configureMCP},
		{Name: "remove", Usage: "Remove a server from wingman.json", ArgsUsage: "<name>", Action: configureMCP},
	}}
}

func configureMCP(_ context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	name := args.First()
	if strings.TrimSpace(name) == "" || cmd.Name == "remove" && args.Len() != 1 {
		return fmt.Errorf("usage: wingman mcp %s %s", cmd.Name, cmd.ArgsUsage)
	}
	var entry *mcp.ServerConfig
	if cmd.Name == "add" {
		switch {
		case cmd.IsSet("url") && args.Len() == 1:
			entry = &mcp.ServerConfig{Type: "remote", URL: cmd.String("url")}
		case !cmd.IsSet("url") && args.Len() > 1:
			entry = &mcp.ServerConfig{Type: "local", Command: args.Tail()}
		default:
			return fmt.Errorf("usage: wingman mcp add %s", cmd.ArgsUsage)
		}
	}
	if err := daemonconfig.UpdateMCP(name, entry); err != nil {
		return err
	}
	_, err := fmt.Fprintln(commandWriter(cmd), "Saved wingman.json. Run 'wingman service restart' to apply the change to a running service.")
	return err
}

func manageMCP(ctx context.Context, cmd *cli.Command) error {
	name := cmd.Args().First()
	if cmd.Name == "list" && cmd.Args().Present() || cmd.Name != "list" && (cmd.Args().Len() != 1 || strings.TrimSpace(name) == "") {
		return fmt.Errorf("usage: wingman mcp %s %s", cmd.Name, cmd.ArgsUsage)
	}
	method, path := "GET", "/mcp"
	if cmd.Name == "connect" || cmd.Name == "disconnect" {
		if name == "." || name == ".." {
			return errors.New("invalid MCP server name")
		}
		method, path = "POST", "/mcp/"+url.PathEscape(name)+"/"+cmd.Name
	} else if cmd.IsSet("directory") {
		query, err := discoveryQuery(cmd)
		if err != nil {
			return err
		}
		path += query
	}
	daemon, err := discoverManagedDaemon(ctx)
	if err != nil {
		return err
	}
	var response struct {
		Servers []mcp.Status `json:"servers"`
	}
	if err := daemon.DoJSON(ctx, method, path, nil, &response); err != nil {
		return err
	}
	out := commandWriter(cmd)
	if name == "" {
		if cmd.Bool("json") {
			return json.NewEncoder(out).Encode(response.Servers)
		}
		table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "NAME\tTYPE\tSTATUS\tTOOLS")
		for _, s := range response.Servers {
			fmt.Fprintf(table, "%s\t%s\t%s\t%d\n", s.Name, s.Type, s.Status, s.ToolCount)
		}
		return table.Flush()
	}
	for _, s := range response.Servers {
		if s.Name != name {
			continue
		}
		if cmd.Bool("json") {
			return json.NewEncoder(out).Encode(s)
		}
		fmt.Fprintf(out, "%s (%s): %s, %d tools\n", s.Name, s.Type, s.Status, s.ToolCount)
		if s.Error != "" {
			fmt.Fprintln(out, s.Error)
		}
		if cmd.Name == "inspect" {
			for _, tool := range s.Tools {
				fmt.Fprintln(out, tool)
			}
		}
		return nil
	}
	return fmt.Errorf("MCP server %q not found", name)
}
