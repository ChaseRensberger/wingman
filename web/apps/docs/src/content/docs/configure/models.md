---
title: "Models"
description: "Select a model, choose a variant, or add a custom model."
---

# Models

Use `provider/model` to select a model. List the models for a provider, then inspect one to see its capabilities:

```bash
wingman models anthropic
wingman models inspect anthropic/claude-sonnet-5-6
```

## Choose a model

In the Console, open the model menu in the composer. On the command line, pass `--model`:

```bash
wingman run --model anthropic/claude-sonnet-5-6 "Explain how tides form."
```

An [agent](/concepts/agents) can have a default `model_ref`. A message can override that default without changing the agent. If neither specifies a model, the run fails before Wingman contacts the provider.

## Model variants

A variant selects a named configuration. For example, `openai/gpt-6.1-terra#high` selects high reasoning effort. Available variants depend on the model.

In the Console, select a variant after choosing a model. Select **Provider default** to clear it.

## Custom models

[Add a provider](/configure/providers#add-a-custom-provider) to make a model available across agents. To route an existing model through a different endpoint, [configure a gateway](/configure/providers#route-a-provider-through-a-gateway).

## Supported Protocols

Custom routes must use one of Wingman's supported protocols:

```text
openai_responses
openai_completions
openai_compatible_chat
anthropic_messages
gemini_generate
```
