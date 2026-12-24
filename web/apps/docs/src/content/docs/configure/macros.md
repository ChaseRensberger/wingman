---
title: "Macros"
description: "Turn a repeated prompt into a slash command."
---

# Macros

A macro turns a Markdown template into a slash command in the Console.

## Create a macro

Save this as `.wingman/macros/review.md` in the session’s working directory:

```md
---
description: Check a change for errors and missing tests.
---

Review $ARGUMENTS. List errors first, then missing tests.
```

Type `/` in the composer and select **review**, or send:

```text
/review the latest commit
```

Wingman replaces `$ARGUMENTS` with `the latest commit`. The filename gives the command its name. A nested file such as `review/security.md` becomes `/review/security`.

## Pass arguments

Use `$1`, `$2`, and so on for separate values. Quotes group words together. The last numbered placeholder receives the remaining arguments. Without placeholders, Wingman appends your text after the template.

Optional `agent` and `model` fields in the frontmatter override the selection for one message. Use an agent ID and a [model reference](/configure/models).
