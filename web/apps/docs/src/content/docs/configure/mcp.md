---
title: "MCP servers"
description: "Connect Model Context Protocol servers and use their tools with Wingman agents."
---

# MCP servers

Connect a Model Context Protocol (MCP) server to make its tools available to agents. Only configure local commands you trust. Wingman runs them with the server’s permissions.

## Add a server

For a local server, put its executable and arguments after `--`:

```bash
wingman mcp add project-tools -- /absolute/path/to/mcp-server
```

For a remote server, supply its HTTP endpoint:

```bash
wingman mcp add company-tools --url https://mcp.example.com/mcp
```

These commands update `wingman.json`. For headers, timeouts, or environment variables, edit the [MCP settings](/reference/config-schema#mcp) directly. Protect the file if you add credentials. Wingman doesn’t support MCP OAuth.

## Use a tool

[Apply the configuration](/configure/config#apply-changes), then check the connection:

```bash
wingman mcp list
wingman mcp inspect company-tools
```

Add the connected tool’s full name to your [agent](/concepts/agents). For example, `search` on `company-tools` becomes `company_tools_search`.

Use `wingman mcp disconnect company-tools` to disconnect temporarily. Set `enabled` to `false` in the configuration to keep it disconnected at startup.
