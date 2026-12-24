---
title: "Skills"
description: "Give agents reusable instructions for specific tasks."
---

# Skills

A skill is a set of instructions an agent can load when a task calls for it. The model sees the description first and loads the full text on demand.

## Create a skill

Save this file as `.wingman/skills/release-notes/SKILL.md` in your project:

```md
---
name: Release notes
description: Write release notes from a list of merged changes.
---

Group changes by feature. Put breaking changes first.
Include a migration step for each breaking change.
```

Ask the agent to use the `release-notes` skill. The directory name is the skill ID. Include a description so the model can discover the skill on its own.

## Install a skill

Review the instructions before installing a skill from a Git repository:

```bash
wingman skills add https://github.com/aminblg/simpleenglish
```

The command requires Git and a repository with one skill. Add `--global` to install it for all projects.

## Where Wingman looks

Wingman loads skills in this order. When IDs match, the last source wins.

1. The built-in `wingskill`, which reads Wingman’s documentation.
2. `~/.config/wingman/skills/`.
3. Directories in [`skills.dirs`](/reference/config-schema#skills).
4. `.wingman/skills/` in the session’s working directory.

Wingman adds the `skill` tool automatically. Use [permissions](/configure/permissions) to restrict access by skill ID.

## Supporting files

Keep supporting files beside `SKILL.md` and refer to them by relative path. Saved runs capture the instructions and up to ten supporting files in path order. Later edits apply to new runs.
