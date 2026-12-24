---
title: "Troubleshooting"
description: "Find server errors and inspect model calls."
---

# Troubleshooting

## The service won’t start

```bash
wingman doctor
wingman service status
wingman debug paths
```

Check the reported configuration and log paths. If you changed `wingman.json`, check for unknown fields and [apply the settings](/configure/config#apply-changes) again.

## A model request failed

Check `wingman auth list` for the credential source and `wingman models` for the exact model reference. In the Console, open **Inspector** and select the failed attempt under **Model calls**.

Review diagnostics before sharing them. They can include private messages, file contents, and tool output.

## Inspect recorded input

Select **Inspect model input** to see the instructions, conversation, tools, and output schema prepared for that attempt. Each retry has its own record. The input shows what Wingman prepared, even if the request never reached the provider.

Use **Copy diagnostics** to collect timing, usage, errors, and request IDs. The provider request ID identifies the upstream call. The Wingman request ID identifies the HTTP request to your server.

## Read logs

```bash
wingman debug logs --follow
```

For a foreground server, use `wingman serve --log-level debug`. Logs go to standard error. The background service also keeps a private log at `${XDG_STATE_HOME:-$HOME/.local/state}/wingman/wingman.log`.

## Common failures

A provider can return HTTP 200 and then report an error in the stream. Check the failure category before retrying.

| Category                              | Meaning                                      |
| ------------------------------------- | -------------------------------------------- |
| `authentication`, `authorization`     | Invalid credentials or denied access         |
| `quota`                               | Exhausted credits or an account limit        |
| `rate_limit`                          | Temporary request throttling                 |
| `content_policy`                      | Provider policy rejection                    |
| `invalid_request`                     | A request that the provider rejects          |
| `unavailable`, `timeout`, `transport` | Provider availability or connection failure  |
| `decoding`                            | Invalid output or a missing completion event |
| `cancellation`                        | Canceled call                                |
| `provider`                            | Other provider failure                       |
