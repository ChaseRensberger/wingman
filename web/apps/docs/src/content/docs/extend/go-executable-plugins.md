---
title: "Writing plugins"
description: "Write and distribute native Go plugins without rebuilding Wingman."
---

# Writing plugins

Build a standalone Go program with `github.com/chaserensberger/wingman/plugin`. Wingman starts the program and communicates over standard input and output. Send diagnostics to standard error.

## Register handlers

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/chaserensberger/wingman/agent/run"
	"github.com/chaserensberger/wingman/plugin"
)

func main() {
	err := plugin.Serve(context.Background(), plugin.Definition{
		ID:      "acme/context",
		Name:    "Acme context",
		Version: "v1.0.0",
		Setup: func(ctx context.Context, host *plugin.Host, config map[string]any) (*plugin.Extension, error) {
			return &plugin.Extension{
				Hooks: run.Hooks{
					TransformSystem: func(ctx context.Context, info run.TransformSystemInfo) (string, error) {
						return info.System + "\n\nKeep answers concise.", nil
					},
				},
			}, nil
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
```

Use a publisher-qualified ID and an exact semantic version with a `v` prefix.
The package ID, executable ID, and catalog release version must agree.

## Use host services

Use `host.Sessions()` to create sessions, send prompts, or check a run. The host supplies the calling client’s identity without handing your plugin the server password.

Store project data with `StorageSet` and secrets with `CredentialSet`. Project data belongs to one directory. Credentials are shared across directories for the same plugin and client.

Handlers can run concurrently. Protect shared state and pass the supplied context to network calls. Wingman also runs `Setup` during validation, so keep irreversible work out of it.

See [plugin capabilities](/extend/plugin-capabilities) for hooks and [the executable plugin runtime](/extend/plugin-runtime) for sign-in, events, and transforms.

## Test a local executable

Build your program, then create a `wingman-plugin.json` in a local plugin directory:

```json
{
  "id": "acme/context",
  "command": ["/absolute/path/to/context-plugin"]
}
```

Validation runs the executable. Only validate code you trust:

```sh
wingman plugin validate /absolute/path/to/plugin-directory
```

## Publish a release

Build an executable for each supported operating system and CPU. For a pure-Go plugin, a Linux build can use:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o context-linux-amd64 .
sha256sum context-linux-amd64
```

Embed required assets with Go's `embed` package. Release artifacts are executable files, not archives.
Plugins that use native libraries must supply and document their runtime requirements.

Upload the executable to an immutable HTTPS release location. Add the package to the catalog maintained by your hub:

```json
{
  "version": 1,
  "packages": [
    {
      "id": "acme/context",
      "name": "Acme context",
      "description": "Project-specific instructions",
      "repository": "https://github.com/acme/context",
      "releases": [
        {
          "version": "v1.0.0",
          "protocol": 2,
          "artifacts": {
            "linux/amd64": {
              "url": "https://github.com/acme/context/releases/download/v1.0.0/context-linux-amd64",
              "sha256": "REPLACE_WITH_THE_64_CHARACTER_SHA256"
            }
          }
        }
      ]
    }
  ]
}
```

Replace the checksum, then validate the catalog:

```sh
wingman plugin validate-catalog catalog.json
```

`minimum_wingman` can require a minimum Wingman release, such as `v1.2.0`.
The installer selects a compatible stable release for the server platform. It rejects changed artifacts for an already installed release version.
Catalog maintainers control publisher namespaces and review submissions. The catalog format does not provide publisher accounts or automated security review.
