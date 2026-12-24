---
title: "Agents"
description: "Choose an agent or create one with its own instructions, model, and tools."
---

# Agents

An agent defines instructions, a default model, and the tools available to the model. A [session](/concepts/sessions) holds the conversation, so you can switch agents without losing the previous messages.

List the agents available in the current project:

```bash
wingman agent list
```

## Create an agent

Give this agent tools to find and read files:

```bash
wingman agent create Reader \
  --instructions "Answer from the files you read. Cite each file by path." \
  --model anthropic/claude-sonnet-5-6 \
  --tool read --tool glob --tool grep
```

From a project directory, ask a question:

```bash
wingman run --agent Reader "Where are the installation instructions?"
```

Use the agent ID if multiple agents share a name. To change the model for one message, pass `--model`.

## Control access

Choose [tools](/concepts/tools) for each agent. Use [permissions](/configure/permissions) to limit what those tools can do. Put guidance shared by all agents in [AGENTS.md](/configure/project-instructions).
