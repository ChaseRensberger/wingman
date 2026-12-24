---
title: "Quick Start"
description: "Install Wingman and send your first message from the terminal."
---

# Quick Start

You’ll need macOS or Linux with a systemd user service, Bash, `curl`, and an Anthropic API key. For other sign-in options, see [Providers](/configure/providers).

## Install Wingman

```bash
curl -fsSL https://wingman.actor/install | bash
```

If your shell can’t find `wingman`, open a new terminal or add `~/.wingman/bin` to `PATH`.

Start the background service as your usual user:

```bash
wingman service start
```

## Connect a provider

```bash
wingman auth login anthropic
```

Enter your API key at the prompt. Wingman prints `Connected anthropic` and stores the key locally.

## Send a message

```bash
wingman run --model anthropic/claude-sonnet-5-6 "How does a sundial work?"
```

Wingman prints the answer and saves the conversation as a session. From the same directory, ask a follow-up:

```bash
wingman run --continue "Would it work on the Moon?"
```

## Open the Console

```bash
wingman console
```

If your browser asks for a username and password, use the [service credentials](/concepts/authentication). Open the saved session to see both messages and their replies.
