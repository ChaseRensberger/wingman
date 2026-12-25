package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/chaserensberger/wingman/agent/session"
	"github.com/chaserensberger/wingman/api"
	"github.com/chaserensberger/wingman/internal/daemonclient"
)

type consoleDaemonClient interface {
	URL() string
	DoJSON(context.Context, string, string, any, any) error
}

func consoleTargetURL(ctx context.Context, client consoleDaemonClient, directories []string) (string, error) {
	if len(directories) == 0 {
		return resolveURL(client.URL(), "/console")
	}
	dir, err := session.ResolveWorkDir(directories[0])
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", errors.New("working directory is required")
	}
	var projects []api.Project
	if err := client.DoJSON(ctx, http.MethodGet, "/projects", nil, &projects); err != nil {
		return "", err
	}
	project, found := consoleProjectForDirectory(projects, dir)
	for attempt := 0; !found && attempt < 2; attempt++ {
		name := filepath.Base(dir)
		for _, existing := range projects {
			if strings.EqualFold(existing.Name, name) {
				name = dir
				break
			}
		}
		err := client.DoJSON(ctx, http.MethodPost, "/projects", api.CreateProjectRequest{Name: name, Path: dir}, &project)
		if err == nil {
			break
		}
		var apiErr *daemonclient.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict {
			return "", err
		}
		// Another invocation can claim this directory or name after the initial list.
		if listErr := client.DoJSON(ctx, http.MethodGet, "/projects", nil, &projects); listErr != nil {
			return "", listErr
		}
		project, found = consoleProjectForDirectory(projects, dir)
		if !found && (name == dir || attempt == 1) {
			return "", fmt.Errorf("create project: %w", err)
		}
	}
	return resolveURL(client.URL(), "/console/sessions/new?"+url.Values{"project": {project.ID}}.Encode())
}

func consoleProjectForDirectory(projects []api.Project, dir string) (api.Project, bool) {
	for _, project := range projects {
		if project.Path != "" && filepath.Clean(project.Path) == dir {
			return project, true
		}
	}
	return api.Project{}, false
}
