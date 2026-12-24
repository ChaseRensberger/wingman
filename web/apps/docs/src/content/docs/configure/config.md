---
title: "Server settings"
description: "Set defaults for the Wingman server."
---

# Server settings

Wingman reads `~/.config/wingman/wingman.json` at startup. If you set `XDG_CONFIG_HOME`, use `$XDG_CONFIG_HOME/wingman/wingman.json`.

## Set server defaults

For example, to use text logs and listen on port `3000`:

```json
{
  "server": {
    "log_format": "text",
    "port": 3000
  }
}
```

All fields are optional. Unknown fields, comments, and trailing commas prevent startup. See the [configuration schema](/reference/config-schema) for valid fields and defaults.

## Apply changes

For the background service, choose the command that matches your change:

- If you changed `server.db` or `plugins.dirs`, run `wingman service start` again. This rewrites the service definition with the new paths. Repeat any startup flags you still need.
- For other changes, run `wingman service restart`.

Saved service settings override the file. Use `wingman service get` to inspect them. For example, `wingman service unset port` restores the configured port and restarts a running service.

For a foreground server, stop and rerun `wingman serve`. Command-line flags override the file.

## Project settings

Keep [instructions](/configure/project-instructions) in `AGENTS.md` and [skills](/configure/skills) and [macros](/configure/macros) in `.wingman/`. Use [provider login](/configure/providers) to save credentials outside the configuration file.
