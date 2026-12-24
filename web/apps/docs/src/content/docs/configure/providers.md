---
title: "Providers"
description: "Connect provider accounts and route model requests."
---

# Providers

Run `wingman auth list` to see which providers are available and how each one authenticates. You can also manage connections under **Providers** in the Console.

## Save credentials

```bash
wingman auth login anthropic
wingman auth status anthropic
```

Enter your key at the prompt. Wingman saves it in the server database so your applications can call [models](/configure/models) without handling the key. To remove it, run `wingman auth logout anthropic`.

## OpenAI Codex subscription

Signing in with ChatGPT replaces your saved OpenAI API key. Saving a key replaces the subscription login. API calls with a key use OpenAI Platform billing.

For a ChatGPT account with Codex access, run:

```bash
wingman auth login openai
```

Follow the browser prompt. For a remote machine, use `wingman auth login openai --method device`. For an API key, use `--method api-key`.

## Environment variables

A foreground server and the Go model library can read keys from the process environment:

| Provider            | Variable             |
| ------------------- | -------------------- |
| Anthropic           | `ANTHROPIC_API_KEY`  |
| OpenAI              | `OPENAI_API_KEY`     |
| OpenCode Zen and Go | `OPENCODE_API_KEY`   |
| Google              | `GEMINI_API_KEY`     |
| OpenRouter          | `OPENROUTER_API_KEY` |
| DeepSeek            | `DEEPSEEK_API_KEY`   |

`wingman service start` and `wingman service restart` import catalog provider keys from your shell into storage.
They do not replace saved credentials. Run `wingman auth list` to check the source.

## Route a provider through a gateway

A gateway forwards model requests to a provider.
Set `provider.<id>.options.baseURL` in `wingman.json` to change a provider destination without changing model references.

This example uses the exe.dev gateway from inside an exe.dev box:

```json
{
  "provider": {
    "openai": {
      "options": {
        "baseURL": "http://169.254.169.254/gateway/llm/openai/v1",
        "auth": false
      }
    }
  }
}
```

`auth: false` prevents Wingman from sending stored or environment credentials on this route.
If omitted or `true`, Wingman uses stored credentials first, then catalog environment variables.
Restart Wingman after route changes.

## Add a custom provider

Use a separate provider ID to keep direct and gateway routes available.
Define its model IDs, protocol, and destination in `wingman.json`:

```json
{
  "provider": {
    "local": {
      "options": { "baseURL": "http://127.0.0.1:8000/v1", "auth": false },
      "models": {
        "my-model": {
          "api": "openai_compatible_chat",
          "capabilities": { "tools": true }
        }
      }
    }
  }
}
```

Replace `my-model`, the URL, and capabilities with values supported by your model server.
After restarting Wingman, select `local/my-model`.
See [Configuration Schema](/reference/config-schema#provider) for route fields and model metadata.
