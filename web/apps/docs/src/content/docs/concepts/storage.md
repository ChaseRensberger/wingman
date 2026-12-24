---
title: "Storage"
description: "Choose a database and protect saved conversations and credentials."
---

# Storage

Wingman stores sessions, agents, tool results, and provider credentials in SQLite. Protect the database and its backups as you would a password.

The default database is `~/.local/share/wingman/wingman.db`. To select another file:

```bash
wingman serve --db /absolute/path/to/wingman.db
```

## Conversation history

Compaction summarizes older messages for the model. The original messages remain available through the [session API](/reference/referenceapi#session-responses). Deleting a session permanently removes its history and run records.

To disable storage for the whole server, use [ephemeral mode](/use-wingman/run-server#storage).

## Database upgrades

Wingman applies database upgrades when it opens the store. It refuses to start if the recorded migration checksums do not match.

If Wingman reports incompatible migration history, do not change the database records to bypass the error.
Stop Wingman and back up the database with any associated `-wal` and `-shm` files.
To start with an empty database, set `--db` to a new path. The new database has no previous sessions, agents, or provider credentials.
