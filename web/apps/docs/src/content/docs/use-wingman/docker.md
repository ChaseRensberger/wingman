---
title: "Docker"
description: "Run Wingman with Docker Compose."
---

# Docker

With Docker and the Compose plugin installed, download Wingman’s [Compose file](https://github.com/chaserensberger/wingman/blob/main/compose.yaml):

```bash
mkdir -p wingman-docker
cd wingman-docker
curl -fsSL https://raw.githubusercontent.com/chaserensberger/wingman/main/compose.yaml -o compose.yaml
```

Create a private `.env` file beside `compose.yaml`. Replace the placeholder with a strong password:

```dotenv
WINGMAN_PASSWORD='replace-with-your-password'
```

Do not commit or share `.env`. Restrict access to the file:

```bash
chmod 600 .env
```

Docker administrators can inspect the password. Start the service:

```bash
docker compose up -d
```

Open `http://127.0.0.1:2424/console/`. Enter the username `wingman` and your password.
Compose keeps your data in a volume, which stores files outside the container.

The Compose file binds Wingman to localhost. For remote access, use a secure tunnel.

## Updates

To update to the latest stable release, run:

```bash
docker compose pull
docker compose up -d
```

To keep a specific version, replace `:latest` in the Compose image with its published release tag.

## Configuration

Keep configuration in `config/wingman.json` beside the Compose file. See [Configuration](/configure/config) for supported fields.
The container does not read your host configuration automatically.
The image starts with `--host 0.0.0.0 --db /data/wingman.db`. These flags override `server.host` and `server.db` in the file.

Create `config/wingman.json` before you start Compose. Make sure that the container user, UID `10001`, can read it.
Add this read-only mount under the service's `volumes` entry, alongside the data volume:

```yaml
volumes:
  - wingman-data:/data
  - ./config/wingman.json:/home/wingman/.config/wingman/wingman.json:ro
```

Edit the host JSON file, then restart Wingman:

```bash
docker compose restart wingman
```

After `.env` or Compose file changes, run:

```bash
docker compose up -d
```

## Project files

Host project directories are not available in the container unless you mount them.
To give Wingman access to a project, add a mount under the service's `volumes` entry:

```yaml
- /absolute/host/project:/workspace
```

Use `/workspace` as the session's working directory.
This mount lets the container modify the host project files. The container user must have the required file permissions.
Existing sessions need a working directory that exists inside the container.
