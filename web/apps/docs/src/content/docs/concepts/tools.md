---
title: "Tools"
description: "Select tools and understand their execution rules."
---

# Tools

An agent’s tool list determines what the model can call. [Permissions](/configure/permissions) determine which calls need approval. Run `wingman debug tools` to see the tools available in this project.

## Built-in tools

| Tool          | Purpose                                      | Needs a working directory |
| ------------- | -------------------------------------------- | ------------------------- |
| `bash`        | Run a shell command.                         | Yes                       |
| `read`        | Read a file or directory.                    | Yes                       |
| `write`       | Create or overwrite a file.                  | Yes                       |
| `edit`        | Replace text in a file.                      | Yes                       |
| `apply_patch` | Apply a patch to files.                      | Yes                       |
| `glob`        | Find files by name pattern.                  | Yes                       |
| `grep`        | Search file contents.                        | Yes                       |
| `webfetch`    | Fetch an HTTP or HTTPS URL.                  | No                        |
| `websearch`   | Search the web.                              | No                        |
| `skill`       | Load skill instructions or supporting files. | No                        |
| `question`    | Request information or a decision.           | No                        |

Use `GET /tools` for current schemas and input fields. It also lists global plugin and connected MCP tools.
Wingman loads the `skill` tool automatically. Add `question` only for saved sessions where the client can [answer questions](/concepts/sessions#questions).

## Files and commands

File tools and `bash` use the session’s working directory. They run with the server’s permissions. Enable `bash` only for trusted work. Its default timeout is two minutes.

`glob` and `grep` respect ignore files and skip hidden files by default. If ripgrep is missing, Wingman downloads and verifies it on the first search. Install ripgrep in advance for offline use.

## Web search configuration

Set these variables in the server process environment, not the browser:

| Provider         | Variables                                                          |
| ---------------- | ------------------------------------------------------------------ |
| Exa, the default | `WINGMAN_WEBSEARCH_PROVIDER=exa`, optional `EXA_API_KEY`           |
| Parallel         | `WINGMAN_WEBSEARCH_PROVIDER=parallel`, optional `PARALLEL_API_KEY` |

The background service doesn’t import these search settings from your shell.

## Durable execution lifecycle

Saved sessions assign each call a `tool_use_id` with a `tlu_` prefix.
This ID differs from the provider's `call_id`, which can repeat.

```text
proposed -> authorized -> started -> completed | failed | interrupted
         \-> declined
```

Wingman saves `started` before execution. Invalid, denied, and skipped calls become `declined` without running.
An `ask` permission rule waits for approval before authorization.

A question tool call can move from `started` to `waiting`.
After the client answers or dismisses the question, the same call resumes and returns the result to the model.
Wingman retains the question identity and answer across server restarts.

After a restart, Wingman reuses saved results. Calls that did not start can continue.
It repeats a started call only when both its saved and current definitions permit replay.
Built-in `read`, `glob`, `grep`, `webfetch`, and `websearch` calls permit replay. Their new results can differ.

File changes, shell commands, MCP tools, and external plugin tools do not permit automatic replay by default.
If a started call has no saved result and cannot be repeated safely, recovery fails with `recovery_blocked`.
Inspect its external effects before submitting replacement work.
See [Sessions](/concepts/sessions#run-status-and-recovery) for recovery limits.

## Custom tools

Connect an [MCP server](/configure/mcp) or [install a plugin](/concepts/plugins), then add its tool names to the agent.
