---
title: "Console"
description: "Open Wingman in your browser and work with saved sessions."
---

# Console

Run `wingman console` to open the local service in your browser. To start a session in the current directory, run:

```bash
wingman console .
```

Wingman opens the workspace for that directory or creates one. The session appears in your history after you send the first message.

If you started Wingman with `wingman serve`, open `/console/` on that server. The default address is `http://localhost:2424/console/`. Use the [server credentials](/concepts/authentication) when prompted.

## Send a message

Choose an agent and a model in the composer. Type your message or enter `/` to select a [project macro](/configure/macros).

If a tool needs [approval](/configure/permissions#interactive-approval), review the action and its target before you allow it. If the agent asks a question, select an option or type your answer. **Dismiss** lets the run continue without an answer. **Stop run** cancels it.

## Review a session

Open **Inspector** from the context usage indicator to [inspect a model call](/use-wingman/observability#inspect-recorded-input).

When Wingman summarizes earlier messages to make room for new ones, expand **Compaction** to read the summary. The original messages stay in your history.
