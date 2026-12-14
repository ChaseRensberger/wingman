package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/chaserensberger/wingman/internal/daemonstate"
	"github.com/chaserensberger/wingman/skill"
	"github.com/urfave/cli/v3"
)

type skillGitRunner func(context.Context, string, ...string) ([]byte, error)

type installedSkill struct {
	ID       string `json:"id"`
	Target   string `json:"target"`
	Revision string `json:"revision"`
}

func skillsCommand() *cli.Command {
	flags := func() []cli.Flag {
		return []cli.Flag{&cli.BoolFlag{Name: "global", Usage: "Use the global skill directory instead of .wingman/skills"}, jsonFlag()}
	}
	return &cli.Command{
		Name:  "skills",
		Usage: "Manage local Agent Skills",
		Commands: []*cli.Command{
			{Name: "list", Usage: "List installed skills", Flags: flags(), Action: manageSkills},
			{Name: "inspect", Usage: "Show a skill's metadata and instructions", ArgsUsage: "<id>", Flags: flags(), Action: manageSkills},
			{Name: "remove", Usage: "Remove a skill file or directory", ArgsUsage: "<id>", Flags: flags(), Action: manageSkills},
			{
				Name:      "add",
				Usage:     "Install one skill from an HTTPS Git repository",
				ArgsUsage: "<repository-url>",
				Arguments: []cli.Argument{&cli.StringArgs{Name: "source", Min: 1, Max: 1}},
				Flags:     flags(),
				Action:    runSkillsAdd,
			},
		},
	}
}

func runSkillsAdd(ctx context.Context, cmd *cli.Command) error {
	root, err := skillInstallRoot(cmd.Bool("global"))
	if err != nil {
		return err
	}
	installed, err := installSkill(ctx, cmd.StringArgs("source")[0], root, runSkillGit)
	if err != nil {
		return err
	}
	if cmd.Bool("json") {
		return json.NewEncoder(commandWriter(cmd)).Encode(installed)
	}
	_, err = fmt.Fprintf(commandWriter(cmd), "Installed skill %q at %s (commit %s)\n", installed.ID, installed.Target, installed.Revision)
	return err
}

type skillSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Location    string `json:"location"`
}

func manageSkills(_ context.Context, cmd *cli.Command) error {
	args := cmd.Args()
	if cmd.Name == "list" && args.Present() || cmd.Name != "list" && (args.Len() != 1 || args.First() == "") {
		return fmt.Errorf("usage: %s %s [--global] [--json]", cmd.FullName(), cmd.ArgsUsage)
	}
	root, err := skillInstallRoot(cmd.Bool("global"))
	if err != nil {
		return err
	}
	items, err := skill.Discover(root)
	if err != nil {
		return err
	}
	out := commandWriter(cmd)
	if cmd.Name == "list" {
		summaries := make([]skillSummary, 0, len(items))
		for _, s := range items {
			summaries = append(summaries, skillSummary{s.ID, s.Name, s.Description, s.Location})
		}
		if cmd.Bool("json") {
			return json.NewEncoder(out).Encode(summaries)
		}
		table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(table, "ID\tNAME\tDESCRIPTION")
		for _, s := range summaries {
			fmt.Fprintf(table, "%s\t%s\t%s\n", s.ID, s.Name, s.Description)
		}
		return table.Flush()
	}
	for _, s := range items {
		if s.ID != args.First() {
			continue
		}
		if cmd.Name == "inspect" {
			if cmd.Bool("json") {
				return json.NewEncoder(out).Encode(s)
			}
			_, err := fmt.Fprintf(out, "%s  %s\n%s\n%s\n\n%s\n", s.ID, s.Name, s.Location, s.Description, s.Content)
			return err
		}
		if err := removeSkill(root, s, items); err != nil {
			return err
		}
		if cmd.Bool("json") {
			return json.NewEncoder(out).Encode(map[string]string{"id": s.ID, "status": "removed"})
		}
		_, err := fmt.Fprintln(out, "Removed skill", s.ID)
		return err
	}
	return fmt.Errorf("skill %q not found in %s", args.First(), root)
}

func removeSkill(root string, s skill.Skill, items []skill.Skill) error {
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	target := s.Location
	if s.BaseDir == base {
		file := filepath.Base(target)
		if filepath.Dir(target) != base || strings.TrimSuffix(file, filepath.Ext(file)) != s.ID || !strings.EqualFold(filepath.Ext(file), ".md") {
			return fmt.Errorf("cannot remove linked skill %q", s.ID)
		}
	} else {
		target = s.BaseDir
		if filepath.Base(target) != s.ID || s.Location != filepath.Join(target, "SKILL.md") {
			return fmt.Errorf("cannot remove linked skill %q", s.ID)
		}
		for _, other := range items {
			if other.ID != s.ID && strings.HasPrefix(other.Location, target+string(filepath.Separator)) {
				return fmt.Errorf("skill %q contains another skill %q", s.ID, other.ID)
			}
		}
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return fmt.Errorf("invalid skill path for %q", s.ID)
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer dir.Close()
	if s.BaseDir == base {
		return dir.Remove(rel)
	}
	return dir.RemoveAll(rel)
}

func skillInstallRoot(global bool) (string, error) {
	if global {
		configDir, err := daemonstate.DefaultConfigDir()
		if err != nil {
			return "", fmt.Errorf("resolve global skill directory: %w", err)
		}
		return filepath.Join(configDir, "skills"), nil
	}
	workDir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve current directory: %w", err)
	}
	return filepath.Join(workDir, ".wingman", "skills"), nil
}

func installSkill(ctx context.Context, source, root string, runGit skillGitRunner) (installedSkill, error) {
	repository, err := skillRepositoryName(source)
	if err != nil {
		return installedSkill{}, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return installedSkill{}, fmt.Errorf("create skill directory: %w", err)
	}
	staging, err := os.MkdirTemp(root, ".wingman-skill-")
	if err != nil {
		return installedSkill{}, fmt.Errorf("create skill staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	clone := filepath.Join(staging, repository)
	if output, err := runGit(ctx, "", "clone", "--depth", "1", source, clone); err != nil {
		return installedSkill{}, fmt.Errorf("clone skill repository: %w: %s", err, strings.TrimSpace(string(output)))
	}
	skills, err := skill.Discover(staging)
	if err != nil {
		return installedSkill{}, fmt.Errorf("discover installed skill: %w", err)
	}
	flat := false
	if len(skills) == 0 {
		skills, err = skill.Discover(clone)
		if err != nil {
			return installedSkill{}, fmt.Errorf("discover installed skill: %w", err)
		}
		flat = len(skills) == 1
	}
	if len(skills) != 1 {
		return installedSkill{}, fmt.Errorf("skill repository must contain exactly one skill, found %d", len(skills))
	}
	target := filepath.Join(root, skills[0].ID)
	if _, err := os.Lstat(target); err == nil {
		return installedSkill{}, fmt.Errorf("skill %q already exists at %s", skills[0].ID, target)
	} else if !os.IsNotExist(err) {
		return installedSkill{}, fmt.Errorf("inspect skill destination: %w", err)
	}
	output, err := runGit(ctx, clone, "rev-parse", "HEAD")
	if err != nil {
		return installedSkill{}, fmt.Errorf("resolve skill revision: %w: %s", err, strings.TrimSpace(string(output)))
	}
	revision := strings.TrimSpace(string(output))
	if revision == "" {
		return installedSkill{}, fmt.Errorf("resolve skill revision: Git returned an empty revision")
	}
	if flat {
		if err := os.Rename(skills[0].Location, filepath.Join(clone, "SKILL.md")); err != nil {
			return installedSkill{}, fmt.Errorf("prepare flat skill: %w", err)
		}
	}
	if err := os.Rename(clone, target); err != nil {
		return installedSkill{}, fmt.Errorf("install skill: %w", err)
	}
	return installedSkill{ID: skills[0].ID, Target: target, Revision: revision}, nil
}

func skillRepositoryName(source string) (string, error) {
	parsed, err := url.ParseRequestURI(source)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("skill source must be an HTTPS Git repository URL")
	}
	repository := strings.TrimSuffix(path.Base(strings.TrimSuffix(parsed.Path, "/")), ".git")
	if repository == "." || repository == "/" || repository == "" {
		return "", fmt.Errorf("skill source must name a Git repository")
	}
	return repository, nil
}

func runSkillGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}
