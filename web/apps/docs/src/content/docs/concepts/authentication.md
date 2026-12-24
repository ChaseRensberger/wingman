---
title: "Authentication"
description: "Authenticate to the Wingman server."
---

# Authentication

Wingman requires HTTP Basic authentication for every route except `/health`. All callers with the credentials have the same access. Use TLS or an SSH tunnel before connecting remotely.

[Provider credentials](/configure/providers) are separate. They let the server call a model provider.

## Managed service credentials

`wingman api` reads the local service address and credentials automatically. For the Console, enter the username and password from `~/.config/wingman/service.env` when the browser prompts you.

`wingman pair` displays the address, credentials, and a QR code. Treat the entire output as a password.

## Direct HTTP requests

To use `curl` with the local service, load its settings in Bash. These commands require `jq`:

```bash
source "${XDG_CONFIG_HOME:-$HOME/.config}/wingman/service.env"
WINGMAN_URL=$(jq -r .url "${XDG_STATE_HOME:-$HOME/.local/state}/wingman/registration.json")
WINGMAN_AUTH="${WINGMAN_USERNAME:-wingman}:${WINGMAN_PASSWORD}"
```

Then send requests with `curl`:

```bash
curl -u "$WINGMAN_AUTH" "$WINGMAN_URL/ready"
```

`WINGMAN_AUTH` is a shell variable for `curl`. Do not store it in a file.
Use the same shell for the [HTTP API examples](/build-clients/http-api-basics).

## Foreground server

If `WINGMAN_PASSWORD` is non-empty, a foreground server uses it. `WINGMAN_USERNAME` then defaults to `wingman`.
Otherwise, the server creates or reuses credentials in `service.env`.

For an explicit server, set `WINGMAN_URL` to its URL. Set `WINGMAN_AUTH` from
that server's credentials.
