---
title: "Self-hosting"
description: "Start Wingman as a foreground process or per-user managed service."
---

# Self-hosting

Wingman listens on `127.0.0.1:2424` by default. Choose a background service for everyday use or a foreground server to manage the process yourself. For containers, see [Docker](/use-wingman/docker).

## Background service

On macOS or Linux with systemd, run as your normal user:

```bash
wingman service start
wingman service status
```

The service starts in the background and saves [credentials](/concepts/authentication) for local clients. Use `wingman service restart` to restart it with the saved flags. `wingman service stop` stops and removes the service.

## Foreground server

```bash
wingman serve
```

From another terminal, run `curl http://127.0.0.1:2424/health`. A healthy server returns `{"status":"ok"}`.

Use `--host` and `--port` to change the listening address. Before allowing remote access, configure TLS or an SSH tunnel. Every caller with the server credentials has the same access.

## Storage

Wingman stores sessions and credentials in `~/.local/share/wingman/wingman.db`. Use `--db` to change the path. See [Storage](/concepts/storage) for backups and upgrades.

Use `wingman serve --ephemeral` to disable storage. Send an inline agent to [POST /run](/reference/referenceapi#one-shot-runs) and supply provider keys through the [server environment](/configure/providers#environment-variables).

## Update Wingman

To install the latest stable release:

```bash
wingman update
```

Wingman compares the download with the release checksum, replaces the executable, and restarts a running managed service.
The executable directory must be writable.
If a package manager manages the executable, use that package manager to update it.

To look for updates without installing them:

```bash
wingman update --check
```

To install a specific release, replace `VERSION` with its version number:

```bash
wingman update --version VERSION
```
