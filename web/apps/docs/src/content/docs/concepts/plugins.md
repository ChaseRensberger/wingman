---
title: "Plugins"
description: "Choose a plugin type and load external tools."
---

# Plugins

Plugins can add tools, change how Wingman prepares a prompt, or connect a model provider. Run `wingman debug plugins` to see what’s active.

**Only install plugins you trust.** Native plugins execute with the server’s operating-system permissions. A checksum verifies the download against the catalog, not the publisher’s trustworthiness.

## Install a published plugin

Configure the server's release catalog in `wingman.json`:

```json
{
  "plugins": {
    "catalog": "https://your-catalog.example/catalog.json"
  }
}
```

Use the URL from your catalog maintainer. After [applying the configuration](/configure/config#apply-changes), search the catalog and install a result by its ID:

```bash
wingman plugin search github
wingman plugin install publisher/plugin
wingman plugin inspect
```

Append a version such as `@v1.2.0` to pin a release. Use `wingman plugin update` or `wingman plugin remove` with the plugin ID. Removal keeps plugin data and executable files. Active runs keep their current version.

## Load a local plugin

Native plugins run as external programs and can add tools, hooks, session actions, model providers, and custom operations.
Put a `wingman-plugin.json` manifest in `~/.config/wingman/plugins/` or one of its immediate subdirectories.
Files ending in `.plugin.json` also load from the plugin directory.
The default plugin path does not follow `XDG_CONFIG_HOME`.

```json
{
  "id": "example.greet",
  "name": "Greeting Plugin",
  "command": ["/absolute/path/to/greet-plugin"]
}
```

Install the program and its runtime before you start Wingman. The manifest starts it directly, without shell expansion.
The program declares its tools during initialization. See [RPC Plugin Protocol](/extend/rpc-plugin-protocol).

Add global directories with `plugins.dirs` in `wingman.json` or a repeated `--plugin-dir` flag.
Disable external plugins with `--no-plugins`.
Project manifests in `<working-directory>/.wingman/plugins/` apply only after you approve that directory:

```sh
wingman plugin trust /absolute/path/to/project
wingman plugin untrust /absolute/path/to/project
```

These paths refer to directories on the server. Approval permits native code execution, not only model tool calls.
Revoking approval prevents new project activations. Already active runs retain their captured plugins until completion.
An unapproved project's plugin manifests do not execute.

A trusted project manifest with the same ID replaces the global definition in that directory. To disable a global external plugin in a project, use:

```json
{
  "id": "publisher/plugin",
  "disabled": true
}
```

## Reload plugins

Run `wingman api reloadRPCPlugins` after changing global manifests. Wingman keeps the current plugins if the replacement fails to load.

Add tool names to the agent’s tool list. Stored agents can select global tools. To use a project-only tool, supply an inline agent to [POST /run](/reference/referenceapi#one-shot-runs).

## Write a plugin

[Build an executable in Go](/extend/go-executable-plugins) for the standard server. For a custom binary, [register a plugin in an embedded session](/extend/plugin-quickstart). See [plugin capabilities](/extend/plugin-capabilities) for available hooks.
