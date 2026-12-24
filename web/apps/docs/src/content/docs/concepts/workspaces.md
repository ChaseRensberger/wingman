---
title: "Workspaces"
description: "Group sessions by project directory."
---

# Workspaces

Run `wingman console .` to start a session in the workspace for the current directory. Wingman creates the workspace if necessary.

## Create a workspace from the terminal

```bash
wingman workspace create . --name Handbook
wingman workspace list
```

Use the returned ID to start a session in that workspace:

```bash
wingman session create --workspace wsp_example
```

Workspace names must be unique within a [client](/concepts/clients). Paths must exist on the Wingman server.

## Change or remove a workspace

Changing the workspace path affects new sessions. Existing sessions keep their working directories. Deleting a workspace keeps its sessions.
