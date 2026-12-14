package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/client"
	"github.com/chaserensberger/wingman/models"
)

func sessionFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "title", Usage: "New session title"},
		&cli.StringFlag{Name: "directory", Aliases: []string{"C"}, Usage: "Working directory (defaults to current directory)"},
		&cli.StringFlag{Name: "workspace", Usage: "Workspace ID instead of a working directory"},
	}
}

func sessionCommand() *cli.Command {
	group := &cli.Command{Name: "session", Usage: "Manage persistent sessions"}
	for _, spec := range []struct{ name, args, usage string }{
		{"list", "", "List sessions, newest first"},
		{"create", "", "Create a session and print its ID"},
		{"get", "<id>", "Show the session transcript"},
		{"export", "<id>", "Write the session detail and transcript as JSON"},
		{"rename", "<id> <title>", "Change a session title"},
		{"delete", "<id>", "Delete a session"},
		{"abort", "<id>", "Cancel active runs"},
		{"runs", "<id>", "List session runs"},
		{"events", "<id>", "Print durable events as JSON lines"},
		{"watch", "<id>", "Replay events and stream updates as JSON lines"},
	} {
		sub := &cli.Command{Name: spec.name, ArgsUsage: spec.args, Usage: spec.usage, Action: manageSession}
		switch spec.name {
		case "events", "watch":
			sub.Flags = []cli.Flag{&cli.Int64Flag{Name: "after", Usage: "Exclusive event sequence number"}}
		case "export":
		default:
			sub.Flags = []cli.Flag{&cli.BoolFlag{Name: "json", Usage: "Print JSON"}}
		}
		if spec.name == "create" {
			sub.Flags = append(sub.Flags, sessionFlags()...)
		}
		group.Commands = append(group.Commands, sub)
	}
	return group
}

func decodeResponse[T any](res *http.Response, err error) (T, error) {
	var value T
	if err != nil {
		return value, err
	}
	defer res.Body.Close()
	err = json.NewDecoder(res.Body).Decode(&value)
	return value, err
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func sessionLocation(cmd *cli.Command) (client.CreateSessionRequest, error) {
	req := client.CreateSessionRequest{Title: optionalString(cmd.String("title")), WorkspaceId: optionalString(cmd.String("workspace"))}
	if req.WorkspaceId != nil {
		if cmd.IsSet("directory") {
			return req, errors.New("choose --workspace or --directory")
		}
		return req, nil
	}
	dir, err := filepath.Abs(cmd.String("directory"))
	req.WorkingDirectory = &dir
	return req, err
}

func listSessions(ctx context.Context, sdk *client.SDK) ([]api.Session, error) {
	return decodeResponse[[]api.Session](sdk.ListSessions(ctx, nil))
}

func printSessions(cmd *cli.Command, items []api.Session) error {
	out := commandWriter(cmd)
	if cmd.Bool("json") {
		return json.NewEncoder(out).Encode(items)
	}
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tUPDATED\tSTATUS\tTITLE")
	for _, s := range items {
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", s.ID, s.UpdatedAt, s.RunStatus, s.Title)
	}
	return table.Flush()
}

func messageText(message models.Message) string {
	var text strings.Builder
	for _, part := range message.Content {
		if p, ok := part.(models.TextPart); ok {
			text.WriteString(p.Text)
		}
	}
	return text.String()
}

func manageSession(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	if args.Len() != len(strings.Fields(cmd.ArgsUsage)) || args.Present() && strings.TrimSpace(args.First()) == "" {
		return fmt.Errorf("usage: wingman session %s %s", cmd.Name, cmd.ArgsUsage)
	}
	sdk, err := client.NewLocal(ctx)
	if err != nil {
		return err
	}
	id := args.First()
	out := commandWriter(cmd)
	enc := json.NewEncoder(out)
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	switch cmd.Name {
	case "list":
		items, err := listSessions(ctx, sdk)
		if err != nil {
			return err
		}
		return printSessions(cmd, items)
	case "create":
		req, err := sessionLocation(cmd)
		if err != nil {
			return err
		}
		created, err := decodeResponse[api.Session](sdk.CreateSession(ctx, nil, req))
		if err != nil {
			return err
		}
		if cmd.Bool("json") {
			return enc.Encode(created)
		}
		_, err = fmt.Fprintln(out, created.ID)
		return err
	case "abort":
		result, err := decodeResponse[api.AbortSessionResponse](sdk.AbortSession(ctx, id, nil))
		if err != nil {
			return err
		}
		if cmd.Bool("json") {
			return enc.Encode(result)
		}
		_, err = fmt.Fprintf(out, "Aborted %d runs\n", result.Aborted)
		return err
	case "runs":
		runs, err := decodeResponse[[]api.SessionRun](sdk.ListSessionRuns(ctx, id, nil))
		if err != nil {
			return err
		}
		if cmd.Bool("json") {
			return enc.Encode(runs)
		}
		fmt.Fprintln(table, "ID\tCREATED\tSTATUS\tAGENT")
		for _, r := range runs {
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", r.ID, r.CreatedAt.Format(time.RFC3339), r.Status, r.Agent.Name)
		}
		return table.Flush()
	case "events", "watch":
		return sessionEvents(ctx, sdk, out, id, cmd.Int64("after"), cmd.Name == "watch")
	}
	detail, err := decodeResponse[api.SessionDetail](sdk.GetSession(ctx, id, nil))
	if err != nil {
		return err
	}
	switch cmd.Name {
	case "delete":
		result, err := decodeResponse[api.StatusResponse](sdk.DeleteSession(ctx, id, &client.DeleteSessionParams{ExpectedVersion: detail.Version}))
		if err != nil {
			return err
		}
		if cmd.Bool("json") {
			return enc.Encode(result)
		}
		_, err = fmt.Fprintln(out, "Deleted", id)
		return err
	case "rename":
		updated, err := decodeResponse[api.Session](sdk.RenameSession(ctx, id, nil, client.RenameSessionRequest{ExpectedVersion: detail.Version, Title: args.Get(1)}))
		if err != nil {
			return err
		}
		if cmd.Bool("json") {
			return enc.Encode(updated)
		}
		_, err = fmt.Fprintln(out, updated.Title)
		return err
	default:
		if cmd.Name == "export" || cmd.Bool("json") {
			return enc.Encode(detail)
		}
		fmt.Fprintf(out, "%s  %s\n", detail.ID, detail.Title)
		for _, message := range detail.History {
			if text := messageText(message); text != "" {
				fmt.Fprintf(out, "\n%s: %s\n", message.Role, text)
			}
		}
		return nil
	}
}

func sessionEvents(ctx context.Context, sdk *client.SDK, out io.Writer, id string, after int64, watch bool) error {
	if after < 0 {
		return errors.New("--after must be non-negative")
	}
	stream, err := sdk.StreamSessionEvents(ctx, id, &client.SessionEventsOptions{After: &after})
	if err != nil {
		return err
	}
	defer stream.Close()
	enc := json.NewEncoder(out)
	for stream.Next() {
		switch stream.Event().Type {
		case api.SessionEventEventsSynchronized:
			if !watch {
				return nil
			}
			continue
		case api.SessionEventEventsResyncRequired:
			return errors.New("event stream requires resynchronization")
		}
		if !watch && stream.Event().Cursor == nil {
			continue
		}
		if err := enc.Encode(json.RawMessage(stream.Frame().Data)); err != nil {
			return err
		}
	}
	if err := stream.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}
