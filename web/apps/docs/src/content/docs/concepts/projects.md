---
title: "Projects"
description: "Group sessions by project directory."
---

# Projects

Run `wingman console .` to start a session in the project for the current directory. Wingman creates the project if necessary.

## Create a project from the terminal

```bash
wingman project create . --name Handbook
wingman project list
```

Use the returned ID to start a session in that project:

```bash
wingman session create --project prj_example
```

Project names must be unique within a [client](/concepts/clients). Paths must exist on the Wingman server.

## Change or remove a project

Changing the project path affects new sessions. Existing sessions keep their working directories. Deleting a project keeps its sessions.
