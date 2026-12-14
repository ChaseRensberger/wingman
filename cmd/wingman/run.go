package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/client"
	"github.com/chaserensberger/wingman/models"
)

func promptCommand() *cli.Command {
	return &cli.Command{
		Name: "run", Usage: "Send a prompt or piped text to an agent", ArgsUsage: "[message...]",
		DisableSliceFlagSeparator: true,
		Flags: append(sessionFlags(),
			jsonFlag(),
			&cli.StringFlag{Name: "agent", Aliases: []string{"a"}, Usage: "Agent ID or name (defaults to Build for new sessions)"},
			&cli.StringFlag{Name: "model", Aliases: []string{"m"}, Usage: "Model reference (provider/model)"},
			&cli.StringFlag{Name: "session", Aliases: []string{"s"}, Usage: "Resume a session by ID"},
			&cli.BoolFlag{Name: "continue", Aliases: []string{"c"}, Usage: "Resume the last updated session in this directory or workspace"},
			&cli.BoolFlag{Name: "ephemeral", Usage: "Run without saving a session"},
			&cli.StringSliceFlag{Name: "file", Aliases: []string{"f"}, Usage: "Append a UTF-8 text file (repeatable)"},
			&cli.StringFlag{Name: "format", Value: "text", Usage: "Output format: text, json, or jsonl"},
		),
		Action: runPrompt,
	}
}

func readPrompt(cmd *cli.Command) (string, error) {
	var prompt strings.Builder
	prompt.WriteString(strings.Join(cmd.Args().Slice(), " "))
	input := cmd.Root().Reader
	if file, ok := input.(*os.File); !ok || !term.IsTerminal(int(file.Fd())) {
		data, err := io.ReadAll(input)
		if err != nil {
			return "", err
		}
		if len(data) > 0 {
			if prompt.Len() > 0 {
				prompt.WriteString("\n\n")
			}
			prompt.Write(data)
		}
	}
	for _, path := range cmd.StringSlice("file") {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&prompt, "\n\nFile: %s\n%s", path, data)
	}
	message := prompt.String()
	if !utf8.ValidString(message) || strings.ContainsRune(message, 0) {
		return "", errors.New("run accepts UTF-8 text only")
	}
	if strings.TrimSpace(message) == "" {
		return "", errors.New("provide a message, pipe text, or use --file")
	}
	return message, nil
}

func latestSession(ctx context.Context, sdk *client.SDK, req client.CreateSessionRequest) (string, error) {
	items, err := listSessions(ctx, sdk)
	if err != nil {
		return "", err
	}
	var id string
	var latest time.Time
	for _, item := range items {
		if req.WorkspaceId != nil {
			if item.WorkspaceID != *req.WorkspaceId {
				continue
			}
		} else if item.WorkDir == "" || filepath.Clean(item.WorkDir) != *req.WorkingDirectory {
			continue
		}
		updated, _ := time.Parse(time.RFC3339Nano, item.UpdatedAt)
		if id == "" || updated.After(latest) {
			id, latest = item.ID, updated
		}
	}
	if id == "" {
		return "", errors.New("no session to continue in this location")
	}
	return id, nil
}

func resolveRunAgent(ctx context.Context, sdk *client.SDK, dir, name string) (api.Agent, error) {
	agents, err := decodeResponse[[]api.Agent](sdk.ListAgents(ctx, &client.ListAgentsParams{WorkingDirectory: optionalString(dir)}))
	if err != nil {
		return api.Agent{}, err
	}
	if name == "" {
		name = "Build"
	}
	var matches []api.Agent
	for _, a := range agents {
		if a.ID == name {
			return a, nil
		}
		if strings.EqualFold(a.Name, name) {
			matches = append(matches, a)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return api.Agent{}, fmt.Errorf("multiple agents named %q; use --agent with an ID", name)
	}
	return api.Agent{}, fmt.Errorf("agent %q not found; use --agent with a name or ID", name)
}

func runPrompt(ctx context.Context, cmd *cli.Command) error {
	id, cont, ephemeral := cmd.String("session"), cmd.Bool("continue"), cmd.Bool("ephemeral")
	if id != "" && cont || ephemeral && (id != "" || cont) {
		return errors.New("choose only one of --session, --continue, and --ephemeral")
	}
	if id != "" && (cmd.IsSet("workspace") || cmd.IsSet("directory")) {
		return errors.New("--session uses its existing location")
	}
	if ephemeral && cmd.IsSet("workspace") {
		return errors.New("--ephemeral does not support --workspace")
	}
	if cmd.IsSet("title") && (id != "" || cont || ephemeral) {
		return errors.New("--title requires a new persistent session")
	}
	format := cmd.String("format")
	if cmd.Bool("json") {
		if cmd.IsSet("format") && format != "json" {
			return errors.New("--json conflicts with --format " + format)
		}
		format = "json"
	}
	if format != "text" && format != "json" && format != "jsonl" {
		return errors.New("--format must be text, json, or jsonl")
	}
	req, err := sessionLocation(cmd)
	if err != nil {
		return err
	}
	message, err := readPrompt(cmd)
	if err != nil {
		return err
	}
	sdk, err := client.NewLocal(ctx)
	if err != nil {
		return err
	}
	if cont {
		id, err = latestSession(ctx, sdk, req)
		if err != nil {
			return err
		}
	}
	name, model := cmd.String("agent"), cmd.String("model")
	if model != "" {
		if _, ok := models.ParseModelRef(model); !ok {
			return errors.New("--model must be provider/model")
		}
	}
	var dir string
	switch {
	case id != "":
		detail, err := decodeResponse[api.SessionDetail](sdk.GetSession(ctx, id, nil))
		if err != nil {
			return err
		}
		dir = detail.WorkDir
		if name == "" || model == "" {
			var previous api.Agent
			if last := detail.LatestModelCall; last != nil && last.AgentID != "" && last.ModelRef != "" {
				previous.ID, previous.ModelRef = last.AgentID, last.ModelRef
			} else {
				runs, err := decodeResponse[[]api.SessionRun](sdk.ListSessionRuns(ctx, id, nil))
				if err != nil {
					return err
				}
				if len(runs) > 0 {
					previous = runs[len(runs)-1].Agent
				}
			}
			if name == "" {
				name = previous.ID
			}
			if model == "" {
				model = previous.ModelRef
			}
		}
	case req.WorkspaceId != nil:
		workspace, err := decodeResponse[api.Workspace](sdk.GetWorkspace(ctx, *req.WorkspaceId, nil))
		if err != nil {
			return err
		}
		dir = workspace.Path
	default:
		dir = *req.WorkingDirectory
	}
	agent, err := resolveRunAgent(ctx, sdk, dir, name)
	output := &runOutput{writer: commandWriter(cmd), format: format}
	var apiErr *client.APIError
	if ephemeral && name == "" && errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotImplemented {
		if model == "" {
			return errors.New("a persistence-disabled daemon requires --model provider/model")
		}
		return runEphemeral(ctx, sdk, client.RunRequest{Agent: &client.AgentSpec{Name: "CLI"}, ModelRef: &model, Message: message, WorkingDirectory: &dir}, output)
	}
	if err != nil {
		return err
	}
	if model == "" && agent.ModelRef == "" {
		return fmt.Errorf("agent %q has no default model; specify --model provider/model", agent.Name)
	}
	if ephemeral {
		return runEphemeral(ctx, sdk, client.RunRequest{AgentId: &agent.ID, ModelRef: optionalString(model), Message: message, WorkingDirectory: &dir}, output)
	}
	if id == "" {
		created, err := decodeResponse[api.Session](sdk.CreateSession(ctx, nil, req))
		if err != nil {
			return err
		}
		id = created.ID
	}
	output.SessionID = id
	fmt.Fprintln(cmd.Root().ErrWriter, "Session:", id)
	admission, err := sdk.AdmitMessage(ctx, id, client.NewMessageAdmission(client.MessageSessionRequest{AgentId: agent.ID, ModelRef: optionalString(model), Message: message}))
	if err != nil {
		return err
	}
	output.RunID = admission.RunId
	return followRun(ctx, sdk, output, cmd.Root().ErrWriter)
}

type runOutput struct {
	writer    io.Writer
	format    string
	SessionID string `json:"session_id,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	Text      string `json:"text"`
}

func (o *runOutput) write(text string) error {
	if text == "" {
		return nil
	}
	switch o.format {
	case "json":
		if o.Text != "" {
			o.Text += "\n"
		}
		o.Text += text
	case "jsonl":
		o.Text = text
		return json.NewEncoder(o.writer).Encode(o)
	default:
		_, err := fmt.Fprintln(o.writer, text)
		return err
	}
	return nil
}

func (o *runOutput) finish() error {
	if o.format == "json" {
		return json.NewEncoder(o.writer).Encode(o)
	}
	return nil
}

func runEphemeral(ctx context.Context, sdk *client.SDK, req client.RunRequest, out *runOutput) error {
	stream, err := sdk.Run(ctx, req)
	if err != nil {
		return err
	}
	defer stream.Close()
	for stream.Next() {
		switch data := stream.Event().Data.(type) {
		case *api.RunMessageEventData:
			if data.Message.Role == models.RoleAssistant {
				if err := out.write(messageText(data.Message)); err != nil {
					return err
				}
			}
		case *api.RunErrorEventData:
			return fmt.Errorf("run failed: %s", data.Message)
		case *api.RunDoneEventData:
			return out.finish()
		}
	}
	return stream.Err()
}

func followRun(ctx context.Context, sdk *client.SDK, out *runOutput, stderr io.Writer) error {
	stream, err := sdk.StreamSessionEvents(ctx, out.SessionID, nil)
	if err != nil {
		return err
	}
	defer stream.Close()
	for stream.Next() {
		event := stream.Event()
		switch event.Type {
		case api.SessionEventTextCompleted:
			data := event.Data.(*api.ContentCompletedEventData)
			if data.RunID == out.RunID {
				if err := out.write(data.Text); err != nil {
					return err
				}
			}
		case api.SessionEventRunCompleted, api.SessionEventRunFailed, api.SessionEventRunAborted:
			data := event.Data.(*api.RunEventData)
			if data.RunID != out.RunID {
				continue
			}
			if event.Type == api.SessionEventRunCompleted {
				return out.finish()
			}
			return fmt.Errorf("%s: %s", event.Type, data.ErrorMessage)
		case api.SessionEventQuestionPending:
			if event.Data.(*api.QuestionEventData).RunID == out.RunID {
				fmt.Fprintln(stderr, "Question pending; open wingman console to respond")
			}
		case api.SessionEventPermissionRequested:
			if event.Data.(*api.PermissionEventData).RunID == out.RunID {
				fmt.Fprintln(stderr, "Permission requested; open wingman console to respond")
			}
		case api.SessionEventEventsResyncRequired:
			return errors.New("run stream requires resynchronization; inspect the session with wingman session get")
		}
	}
	if err := stream.Err(); err != nil {
		return err
	}
	return fmt.Errorf("stream ended before run %s finished", out.RunID)
}
