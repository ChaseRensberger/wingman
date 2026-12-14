package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v3"

	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/client"
	"github.com/chaserensberger/wingman/question"
)

func requestCommand(kind string) *cli.Command {
	label := "permission requests"
	if kind == "question" {
		label = "questions"
	}
	return &cli.Command{Name: kind, Usage: "Inspect session " + label, Commands: []*cli.Command{
		{Name: "list", Usage: "List " + label + " across sessions", Flags: []cli.Flag{
			&cli.StringFlag{Name: "session", Aliases: []string{"s"}, Usage: "Limit results to one session"},
			&cli.BoolFlag{Name: "pending", Usage: "Only show requests awaiting a response"},
			jsonFlag(),
		}, Action: func(ctx context.Context, cmd *cli.Command) error {
			return listRequests(ctx, cmd, kind)
		}},
	}}
}

func listRequests(ctx context.Context, cmd *cli.Command, kind string) error {
	id := cmd.String("session")
	if cmd.Args().Present() || cmd.IsSet("session") && (strings.TrimSpace(id) == "" || id == "." || id == "..") {
		return errors.New("usage: " + cmd.FullName() + " [--session <id>] [--pending] [--json]")
	}
	sdk, err := client.NewLocal(ctx)
	if err != nil {
		return err
	}
	sessions := []api.Session{{ID: id}}
	if id == "" {
		sessions, err = listSessions(ctx, sdk)
		if err != nil {
			return err
		}
	}
	permissions := []api.PermissionRequest{}
	questions := []question.Question{}
	for _, session := range sessions {
		if kind == "permission" {
			items, err := decodeResponse[[]api.PermissionRequest](sdk.ListPermissionRequests(ctx, session.ID, nil))
			if err != nil {
				return fmt.Errorf("session %s: %w", session.ID, err)
			}
			for _, item := range items {
				if !cmd.Bool("pending") || item.Status == "pending" {
					permissions = append(permissions, item)
				}
			}
		} else {
			items, err := decodeResponse[[]question.Question](sdk.ListQuestions(ctx, session.ID, nil))
			if err != nil {
				return fmt.Errorf("session %s: %w", session.ID, err)
			}
			for _, item := range items {
				if !cmd.Bool("pending") || item.Status == "pending" {
					questions = append(questions, item)
				}
			}
		}
	}
	out := commandWriter(cmd)
	if cmd.Bool("json") {
		if kind == "permission" {
			return json.NewEncoder(out).Encode(permissions)
		}
		return json.NewEncoder(out).Encode(questions)
	}
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	if kind == "permission" {
		fmt.Fprintln(table, "ID\tSESSION\tSTATUS\tACTION\tRESOURCES")
		for _, p := range permissions {
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", p.ID, p.SessionID, p.Status, p.Action, strings.Join(p.Resources, ", "))
		}
	} else {
		fmt.Fprintln(table, "ID\tSESSION\tSTATUS\tQUESTION")
		for _, q := range questions {
			for _, prompt := range q.Questions {
				fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", q.ID, q.SessionID, q.Status, prompt.Question)
			}
		}
	}
	return table.Flush()
}
