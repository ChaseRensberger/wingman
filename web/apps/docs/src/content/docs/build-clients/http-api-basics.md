---
title: "HTTP API"
description: "Send a message and follow the reply over HTTP."
---

# HTTP API

Create a session with `curl`, send a message, and follow the reply. You’ll need `jq`, a [connected provider](/configure/providers), and the [server URL and credentials](/concepts/authentication#direct-http-requests).

## Create a session

```bash
SESSION_ID=$(curl -fsS -u "$WINGMAN_AUTH" "$WINGMAN_URL/sessions" \
  -H 'Content-Type: application/json' \
  -d '{"title":"First session"}' | jq -er .id)
```

By default, the session belongs to Wingman’s built-in client. To group your application’s sessions separately, [register a client](/concepts/clients) and send its ID with every request.

## Send a message

Find **Assist**, a built-in agent that works without a directory. Agents with file or shell tools need a `working_directory` or a workspace with a path when you create the session.

```bash
AGENT_ID=$(curl -fsS -u "$WINGMAN_AUTH" "$WINGMAN_URL/agents" \
  | jq -er 'map(select(.name == "Assist")) |
    if length == 1 then .[0].id else error("Expected exactly one Assist agent") end')
```

If several agents share that name, set `AGENT_ID` to the ID of the one you want from `GET /agents`.

Send the first message using the model from the [quickstart](/start-here/quickstart):

```bash
: "${AGENT_ID:?Set AGENT_ID before sending a message}"
curl -fsS -u "$WINGMAN_AUTH" "$WINGMAN_URL/sessions/$SESSION_ID/message" \
  -H 'Content-Type: application/json' \
  -d "$(jq -n --arg agent "$AGENT_ID" '{
    request_id: "first-message",
    agent_id: $agent,
    model_ref: "anthropic/claude-sonnet-5-6",
    message: "How does a sundial work?"
  }')"
```

`202 Accepted` means Wingman saved the request. The response includes a `run_id`. If the connection drops before you receive it, retry the same request with the same `request_id`. Use a new ID for each new message.

## Follow the reply

```bash
curl -N -u "$WINGMAN_AUTH" "$WINGMAN_URL/sessions/$SESSION_ID/events?after=0"
```

Look for `session.message.created` events. The stream stays open for later messages. Press Ctrl+C to disconnect.

See [Streaming](/build-clients/streaming-events) for reconnection and the [API reference](/reference/referenceapi) for request and response formats.
