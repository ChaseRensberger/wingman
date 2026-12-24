---
title: "Command line"
description: "Send prompts, attach files, and use Wingman in a pipeline."
---

# Command line

After [setup](/start-here/quickstart), use `wingman run` to start a session in the current directory.

```bash
wingman run --model anthropic/claude-sonnet-5-6 "Explain the layout of this project."
```

New sessions use the **Build** agent by default. Supply `--model` unless the agent has a default model. Pass `--agent` to [choose another agent](/concepts/agents).

## Include a file

```bash
wingman run --model anthropic/claude-sonnet-5-6 --file README.md "List the installation steps."
```

Repeat `--file` to include more UTF-8 text files. Wingman sends their contents to the model.

## Pipe text into Wingman

```bash
git diff --stat | wingman run --model anthropic/claude-sonnet-5-6 --ephemeral "Summarize the scope of these changes."
```

`--ephemeral` skips session storage. For scripts, use `--format json` for one result or `--format jsonl` for a stream of updates.

## Continue a conversation

```bash
wingman run --continue "Which files should I read first?"
```

`--continue` selects the most recently updated session in this directory. To [resume a specific session](/concepts/sessions), pass `--session` with its ID.

See the [CLI reference](/reference/cli) for commands and flags.
