---
title: "Clients"
description: "Group sessions and workspaces by application."
---

# Clients

A client ID groups an application’s sessions and workspaces. Requests without `X-Wingman-Client` use the default client, `cli_wingclient`.

Client IDs do not restrict access. Anyone with the [server credentials](/concepts/authentication) can select any registered client.

## Register an application

```bash
wingman clients create --id cli_example --name "Example app"
```

Choose a stable ID starting with `cli_` and a unique display name. Include the same ID on every request from the application:

```bash
wingman api get /sessions -H 'X-Wingman-Client: cli_example'
```

In Go, use `WithClientID`. In TypeScript, pass the ID as `clientName`.
