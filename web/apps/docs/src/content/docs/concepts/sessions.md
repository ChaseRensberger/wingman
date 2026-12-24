---
title: "Sessions"
description: "Resume a conversation and check the status of a run."
---

# Sessions

A session saves your messages, the agent’s replies, and tool results. Each message you send starts a **run**. A run can include several model calls and tool calls before the agent replies.

## Resume a session

```bash
wingman session list
```

Copy a session ID from the list. Replace `ses_example` with that ID:

```bash
wingman session get ses_example
wingman run --session ses_example "What did we decide?"
```

Wingman reuses the previous agent and model unless you choose others. Deleting a session permanently removes its history and run records.

## Workspaces

A [workspace](/concepts/workspaces) groups sessions and can give them a working directory on the server. Run `wingman console .` to open a new session in the current project.

## Questions

When a run waits for input, open the [Console](/use-wingman/web-ui) to answer or dismiss the question. Closing the browser leaves the question pending.

Clients can list questions with `GET /sessions/{id}/questions`. Send answers in prompt order to `POST /sessions/{id}/questions/{questionID}/reply`. See the [TypeScript example](/build-clients/typescript-sdk#answer-questions).

## Run status and recovery

```bash
wingman session runs ses_example
wingman session watch ses_example
```

Press Ctrl+C to stop watching. The run continues on the server. To cancel active work, use `wingman session abort ses_example`.

After a restart, Wingman resumes queued work and reuses saved results. Retrying an interrupted model call can incur another charge. If Wingman can’t safely repeat a [tool call](/concepts/tools#durable-execution-lifecycle), the run fails with `recovery_blocked`. Check what changed before submitting the work again.

## Temporary runs

Use `wingman run --ephemeral` for a single prompt without saved history. Applications can use [POST /run](/reference/referenceapi#one-shot-runs).
