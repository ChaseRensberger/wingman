---
title: "CLI"
description: "Wingman commands and runtime flags."
---

# CLI

Run `wingman <command> --help` for flags and arguments. For examples, see [Command line](/use-wingman/command-line).

## Commands

| Command                            | Purpose                                                                          |
| ---------------------------------- | -------------------------------------------------------------------------------- |
| `run [message]`                    | Send a prompt, piped text, or a file.                                            |
| `console [directory]`              | Open the Console, optionally in a project.                                       |
| `session`                          | List, resume, watch, export, or cancel work in saved sessions.                   |
| `project`                          | Group sessions by directory.                                                     |
| `agent`                            | List, create, edit, or delete agents.                                            |
| `models [provider]`                | List models. Use `models inspect <provider/model>` for details.                  |
| `auth`                             | List providers, sign in, check status, or sign out.                              |
| `permission list`, `question list` | Inspect requests. Add `--pending` for unanswered requests.                       |
| `skills add <url>`                 | Install a skill from Git. Add `--global` for all projects.                       |
| `mcp`                              | Configure and inspect MCP servers.                                               |
| `plugin`                           | Manage plugins and project trust.                                                |
| `api`                              | Call the local service with its credentials.                                     |
| `clients create`                   | Register a client identity.                                                      |
| `pair`                             | Display the service address, credentials, and QR code. Keep this output private. |
| `serve`                            | Run a foreground server.                                                         |
| `service`                          | Manage the background service and its settings.                                  |
| `doctor`                           | Check local settings and service health.                                         |
| `debug`                            | Inspect paths, configuration, runtime state, and logs.                           |
| `completion`                       | Generate shell completions.                                                      |
| `version`                          | Print the installed version, commit, and build date.                             |
| `update`                           | [Install a release](/use-wingman/run-server#update-wingman).                     |

## Run flags

| Flag                | Purpose                                                                              |
| ------------------- | ------------------------------------------------------------------------------------ |
| `--agent`, `-a`     | Agent name or ID. New sessions default to Build.                                     |
| `--model`, `-m`     | Model reference. Required if the agent has no default and no previous model applies. |
| `--session`, `-s`   | Resume a session by ID.                                                              |
| `--continue`, `-c`  | Resume the most recently updated session in this directory or project.               |
| `--ephemeral`       | Run without saving a session.                                                        |
| `--directory`, `-C` | Working directory. Defaults to the current directory.                                |
| `--project`         | Project ID in place of a directory.                                                  |
| `--title`           | Title for a new saved session.                                                       |
| `--file`, `-f`      | Append a UTF-8 file. Repeat for additional files.                                    |
| `--format`          | `text` (default), `json`, or `jsonl`.                                                |

Choose at most one of `--session`, `--continue`, and `--ephemeral`.

## Runtime flags

`serve` and `service start` accept these flags. Configuration-file values replace the defaults shown here.

| Flag           | Default                             | Purpose                                                     |
| -------------- | ----------------------------------- | ----------------------------------------------------------- |
| `--host`       | `127.0.0.1`                         | Listen address.                                             |
| `--port`       | `2424`                              | Listen port.                                                |
| `--db`         | `~/.local/share/wingman/wingman.db` | Database path.                                              |
| `--ephemeral`  | `false`                             | Run without saved resources.                                |
| `--log-format` | `json`                              | `json` or `text`.                                           |
| `--log-level`  | `info`                              | `debug`, `info`, `warn`, or `error`.                        |
| `--plugin-dir` | None                                | Extra global plugin directory. Repeat for more directories. |
| `--no-plugins` | `false`                             | Disable external plugins.                                   |

`service start` saves explicit `--host`, `--port`, `--log-level`, and `--log-format` values. They override `wingman.json` across restarts. Use `service get`, `service set`, and `service unset` to manage these settings.

## API command

`wingman api` finds the managed local server and adds its credentials.
Use an HTTP method and path, or an OpenAPI operation ID:

```bash
wingman api get /sessions
wingman api createSession -d '{"title":"First session"}'
wingman api streamSessionEvents --param id=ses_example --param after=0
```

Replace `ses_example` with an existing session ID.
Use `--param name=value` for path and query parameters.
The command reads operation IDs from the server's `/openapi.json`.

`-d` or `--data` supplies a JSON body. Repeat `-H` or `--header` for extra headers.
Response bodies stream to standard output. HTTP errors print the response body and exit with an error.
For a foreground or remote server, use direct HTTP or an SDK instead.
