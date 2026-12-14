package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/urfave/cli/v3"

	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/models"
)

func resourceCommand(name, usage, args string, action cli.ActionFunc, flags ...cli.Flag) *cli.Command {
	return &cli.Command{Name: name, Usage: usage, ArgsUsage: args, Flags: append(flags, jsonFlag()), Action: func(ctx context.Context, cmd *cli.Command) error {
		n := cmd.Args().Len()
		if args == "" && n != 0 || args == "[directory]" && n > 1 || strings.HasPrefix(args, "<") && (n != 1 || strings.TrimSpace(cmd.Args().First()) == "") {
			return fmt.Errorf("usage: %s %s", cmd.FullName(), args)
		}
		if args == "<id>" && (cmd.Args().First() == "." || cmd.Args().First() == "..") {
			return errors.New("invalid ID")
		}
		return action(ctx, cmd)
	}}
}

func deleteResource(ctx context.Context, cmd *cli.Command, daemon managedDaemonAPI, path string) error {
	var result api.StatusResponse
	if err := daemon.DoJSON(ctx, "DELETE", path, nil, &result); err != nil {
		return err
	}
	out := commandWriter(cmd)
	if cmd.Bool("json") {
		return json.NewEncoder(out).Encode(result)
	}
	_, err := fmt.Fprintln(out, "Deleted", cmd.Args().First())
	return err
}

func workspaceCommand() *cli.Command {
	name := func() cli.Flag { return &cli.StringFlag{Name: "name", Usage: "Workspace name"} }
	edit := resourceCommand("edit", "Update a workspace name or directory", "<id>", manageWorkspace, name(), &cli.StringFlag{Name: "path", Usage: "Directory for new sessions"})
	edit.Aliases = []string{"update"}
	return &cli.Command{Name: "workspace", Usage: "Manage saved working directories", Commands: []*cli.Command{
		resourceCommand("list", "List workspaces", "", manageWorkspace),
		resourceCommand("create", "Save a directory and print its workspace ID", "[directory]", manageWorkspace, name()),
		resourceCommand("get", "Show a workspace", "<id>", manageWorkspace),
		edit,
		resourceCommand("sessions", "List sessions linked to a workspace", "<id>", manageWorkspace),
		resourceCommand("delete", "Remove a workspace and keep its sessions", "<id>", manageWorkspace),
	}}
}

func manageWorkspace(ctx context.Context, cmd *cli.Command) error {
	method, path := "GET", "/workspaces"
	arg := cmd.Args().First()
	var body any
	if cmd.Name == "create" {
		dir, err := filepath.Abs(arg)
		if err != nil {
			return err
		}
		method, body = "POST", api.CreateWorkspaceRequest{Name: cmd.String("name"), Path: dir}
	} else if cmd.Name != "list" {
		path += "/" + url.PathEscape(arg)
	}
	if cmd.Name == "edit" {
		req := api.UpdateWorkspaceRequest{}
		if cmd.IsSet("name") {
			req.Name = optionalString(strings.TrimSpace(cmd.String("name")))
			if req.Name == nil {
				return errors.New("--name must not be empty")
			}
		}
		if cmd.IsSet("path") {
			dir, err := filepath.Abs(cmd.String("path"))
			if err != nil {
				return err
			}
			req.Path = &dir
		}
		if req.Name == nil && req.Path == nil {
			return errors.New("specify --name or --path")
		}
		method, body = "PUT", req
	}
	daemon, err := discoverManagedDaemon(ctx)
	if err != nil {
		return err
	}
	out := commandWriter(cmd)
	switch cmd.Name {
	case "delete":
		return deleteResource(ctx, cmd, daemon, path)
	case "sessions":
		var sessions []api.Session
		if err := daemon.DoJSON(ctx, method, path+"/sessions", nil, &sessions); err != nil {
			return err
		}
		return printSessions(cmd, sessions)
	case "list":
		var items []api.Workspace
		if err := daemon.DoJSON(ctx, method, path, nil, &items); err != nil {
			return err
		}
		if cmd.Bool("json") {
			return json.NewEncoder(out).Encode(items)
		}
		table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "ID\tNAME\tDIRECTORY")
		for _, w := range items {
			fmt.Fprintf(table, "%s\t%s\t%s\n", w.ID, w.Name, w.Path)
		}
		return table.Flush()
	}
	var workspace api.Workspace
	if err := daemon.DoJSON(ctx, method, path, body, &workspace); err != nil {
		return err
	}
	if cmd.Bool("json") {
		return json.NewEncoder(out).Encode(workspace)
	}
	if cmd.Name == "create" {
		_, err = fmt.Fprintln(out, workspace.ID)
	} else {
		_, err = fmt.Fprintln(out, workspace.ID, workspace.Name, workspace.Path)
	}
	return err
}

func agentCommand() *cli.Command {
	flags := func() []cli.Flag {
		return []cli.Flag{
			&cli.StringFlag{Name: "model", Aliases: []string{"m"}, Usage: "Default provider/model"},
			&cli.StringFlag{Name: "instructions", Usage: "Agent instructions"},
			&cli.StringFlag{Name: "instructions-file", Usage: "Read instructions from a file or - for stdin"},
			&cli.StringSliceFlag{Name: "tool", Usage: "Replace the tool list (repeatable)"},
		}
	}
	edit := resourceCommand("edit", "Update selected agent fields", "<id>", manageAgent, append(flags(), &cli.StringFlag{Name: "name", Usage: "New name"}, &cli.BoolFlag{Name: "clear-tools", Usage: "Remove all assigned tools"})...)
	edit.Aliases = []string{"update"}
	return &cli.Command{Name: "agent", Usage: "Manage agents", Commands: []*cli.Command{
		resourceCommand("list", "List agents available to this project", "", manageAgent, directoryFlag()),
		resourceCommand("get", "Show an agent definition", "<id>", manageAgent, directoryFlag()),
		resourceCommand("create", "Create an agent and print its ID", "<name>", manageAgent, flags()...),
		edit,
		resourceCommand("delete", "Delete a stored agent", "<id>", manageAgent),
	}}
}

func agentFields(cmd *cli.Command) (map[string]any, error) {
	fields := map[string]any{}
	if cmd.Name == "create" {
		fields["name"] = strings.TrimSpace(cmd.Args().First())
	} else if cmd.IsSet("name") {
		name := strings.TrimSpace(cmd.String("name"))
		if name == "" {
			return nil, errors.New("--name must not be empty")
		}
		fields["name"] = name
	}
	if cmd.IsSet("model") {
		ref := cmd.String("model")
		if _, ok := models.ParseModelRef(ref); !ok && ref != "" {
			return nil, errors.New("--model must be provider/model")
		}
		fields["model_ref"] = ref
	}
	if cmd.IsSet("instructions-file") {
		if cmd.IsSet("instructions") {
			return nil, errors.New("choose --instructions or --instructions-file")
		}
		var data []byte
		var err error
		if path := cmd.String("instructions-file"); path == "-" {
			data, err = io.ReadAll(cmd.Root().Reader)
		} else {
			data, err = os.ReadFile(path)
		}
		if err != nil {
			return nil, err
		}
		if !utf8.Valid(data) {
			return nil, errors.New("instructions must be UTF-8 text")
		}
		fields["instructions"] = string(data)
	} else if cmd.IsSet("instructions") {
		fields["instructions"] = cmd.String("instructions")
	}
	if cmd.Bool("clear-tools") {
		if cmd.IsSet("tool") {
			return nil, errors.New("choose --tool or --clear-tools")
		}
		fields["tools"] = []string{}
	} else if cmd.IsSet("tool") {
		fields["tools"] = cmd.StringSlice("tool")
	}
	if len(fields) == 0 {
		return nil, errors.New("specify at least one agent field to update")
	}
	return fields, nil
}

func manageAgent(ctx context.Context, cmd *cli.Command) error {
	path, method := "/agents", "GET"
	if cmd.Args().Present() && cmd.Name != "create" {
		path += "/" + url.PathEscape(cmd.Args().First())
	}
	var body any
	switch cmd.Name {
	case "list", "get", "agents":
		query, err := discoveryQuery(cmd)
		if err != nil {
			return err
		}
		path += query
	case "create", "edit":
		fields, err := agentFields(cmd)
		if err != nil {
			return err
		}
		body = fields
		method = "POST"
		if cmd.Name == "edit" {
			method = "PUT"
		}
	}
	daemon, err := discoverManagedDaemon(ctx)
	if err != nil {
		return err
	}
	out := commandWriter(cmd)
	switch cmd.Name {
	case "delete":
		return deleteResource(ctx, cmd, daemon, path)
	case "list", "agents":
		var agents []api.Agent
		if err := daemon.DoJSON(ctx, method, path, nil, &agents); err != nil {
			return err
		}
		if cmd.Bool("json") {
			return json.NewEncoder(out).Encode(agents)
		}
		table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "ID\tNAME\tMODEL\tTOOLS")
		for _, a := range agents {
			fmt.Fprintf(table, "%s\t%s\t%s\t%d\n", a.ID, a.Name, a.ModelRef, len(a.Tools))
		}
		return table.Flush()
	}
	var agent api.Agent
	if err := daemon.DoJSON(ctx, method, path, body, &agent); err != nil {
		return err
	}
	if cmd.Bool("json") {
		return json.NewEncoder(out).Encode(agent)
	}
	if cmd.Name == "create" {
		_, err = fmt.Fprintln(out, agent.ID)
	} else {
		_, err = fmt.Fprintf(out, "%s  %s\nModel: %s\nTools: %s\n\n%s\n", agent.ID, agent.Name, agent.ModelRef, strings.Join(agent.Tools, ", "), agent.Instructions)
	}
	return err
}
