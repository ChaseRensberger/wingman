---
title: "TypeScript SDK"
description: "Call Wingman and read event streams from TypeScript."
---

# TypeScript SDK

Create a session and print its ID from Node.js 20 or later, or Bun.

## Install

Replace `VERSION` with the version from `wingman version`, without the leading `v`:

```bash
npm install @wingman-actor/client@VERSION
```

## Connect

For the local service, load the URL and credentials into your shell with `jq`:

```bash
set -a
source "${XDG_CONFIG_HOME:-$HOME/.config}/wingman/service.env"
WINGMAN_URL=$(jq -r .url "${XDG_STATE_HOME:-$HOME/.local/state}/wingman/registration.json")
set +a
```

For a remote server, set `WINGMAN_URL`, `WINGMAN_USERNAME`, and `WINGMAN_PASSWORD` to its [connection details](/concepts/authentication). Use an HTTPS origin without a path.

Save this as `session.mts`:

```ts
import { createWingmanClient } from "@wingman-actor/client";

const client = createWingmanClient({
  baseUrl: process.env.WINGMAN_URL!,
  username: process.env.WINGMAN_USERNAME,
  password: process.env.WINGMAN_PASSWORD,
});

const session = await client.sessions.create({ title: "First session" });
console.log(session?.id);
```

Run `bun session.mts` or `npx tsx session.mts`. The printed ID identifies the new session in `wingman session list` on the server.

## Send a message

Connect [Anthropic](/configure/providers) and append this code to `session.mts`. Use **Assist** because this session has no working directory. Agents with file or shell tools need a directory on the server.

```ts
import { newMessageAdmission } from "@wingman-actor/client";

if (!session) throw new Error("Missing session");
const sessionID = session.id;
const agents = await client.agents.list();
const [assist, duplicate] = agents?.filter((agent) => agent.name === "Assist") ?? [];
if (!assist || duplicate) throw new Error("Expected exactly one Assist agent");
const request = newMessageAdmission({
  agent_id: assist.id,
  model_ref: "anthropic/claude-sonnet-5-6",
  message: "How does a sundial work?",
});
await client.sessions.admit(sessionID, request);
```

If several agents share that name, filter by `agent.id` instead. If the connection drops, retry with the same `request` object.

Follow the reply with `client.sessions.streamEvents(sessionID, { after: 0 })`. See [Streaming](/build-clients/streaming-events) for replay and reconnection.

## Answer questions

After a connection or reload, use `sessions.questions.list` to find pending questions.
Use the session event stream to receive later question changes.
Supply one array of answers for each prompt, in the same order:

```ts
const questions = await client.sessions.questions.list(sessionID);
const pending = questions?.find((question) => question.status === "pending");
if (pending) {
  // Replace this example with answers collected by your client.
  await client.sessions.questions.reply(sessionID, pending.id, {
    status: "answered",
    answers: [["Use the existing design"]],
  });
}
```

To dismiss a question, send `{ status: "dismissed" }` without answers.
The owning client must answer or dismiss tool questions before the model can continue.
See [Questions](/concepts/sessions#questions) for cancellation and retry behavior.

## Browser applications

Serve your application from the Wingman origin or use a backend proxy. Wingman doesn’t enable CORS. Never ship server credentials in browser code.

See the [TypeScript client API](/reference/typescript-client-api) for methods and error types.
