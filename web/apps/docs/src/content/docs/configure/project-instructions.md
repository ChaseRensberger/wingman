---
title: "Project instructions"
description: "Give agents shared instructions in AGENTS.md."
---

# Project instructions

Create `AGENTS.md` in your project directory on the Wingman server. Include conventions that apply to every task in the project.

```md
Run `bun test` before submitting changes.
Use sentence case for headings.
```

## Which files apply?

Wingman reads `~/.config/wingman/AGENTS.md` first, then each `AGENTS.md` from the filesystem root down to the session’s working directory. Sessions without a directory use only the global file.

When the agent reads a file in a subdirectory, Wingman also picks up instructions along that path. For example, reading `web/index.ts` brings `web/AGENTS.md` into the session.

Wingman rereads these files before each model call. To see which instructions applied to an earlier call, open [Inspector](/use-wingman/observability#inspect-recorded-input).

Use [permissions](/configure/permissions) to enforce access restrictions. Instructions alone can’t block a tool call.
