---
title: "Permissions"
description: "Allow tools, block actions, or require approval."
---

# Permissions

An agent's `tools` list decides which tools the model can call.
Permission rules decide whether each call runs.
Without a matching rule, file access outside the working directory requires approval. Other calls run without approval.

| Effect  | Result                                           |
| ------- | ------------------------------------------------ |
| `allow` | Run the tool.                                    |
| `ask`   | Wait for approval.                               |
| `deny`  | Block the call and return an error to the model. |

## Write rules

Put server-wide rules in `wingman.json`. Set an action to `allow`, `ask`, or `deny`, or use patterns to match specific resources. The last matching rule wins, so put exceptions last.

```json
{
  "permissions": {
    "read": { "*": "allow", "*.env": "ask", "*.env.*": "ask", "*.env.example": "allow" },
    "edit": "ask",
    "bash": { "*": "ask", "git status*": "allow", "git push *": "deny" }
  }
}
```

If a call touches multiple resources, a denial for any one blocks the call.

| Action                  | Resource                                                         |
| ----------------------- | ---------------------------------------------------------------- |
| `read`                  | File or directory path                                           |
| `edit`                  | Paths changed by `edit`, `write`, or `apply_patch`               |
| `grep`, `glob`          | Search pattern                                                   |
| `bash`                  | Command string                                                   |
| `webfetch`              | URL                                                              |
| `websearch`             | Search query                                                     |
| `skill`                 | Skill ID                                                         |
| MCP or plugin tool name | `*`, unless the tool declares another action and resource fields |

Resource patterns use wildcards. `*` matches any sequence, including `/`. `?` matches one byte.
These are not filesystem glob rules. For example, `docs/*.md` also matches `docs/api/client.md`.

For one rule across all actions, use `"permissions": "ask"`.
The API also accepts ordered arrays of `{ "action": "bash", "resource": "*", "effect": "ask" }` rules.

## File access

Wingman matches relative paths inside the working directory and absolute paths outside it. It resolves symbolic links before checking access. Outside directory requests end in `/*` and cover subdirectories.

By default, outside reads and changes need separate approvals. A broad rule such as `"read": "allow"` also allows outside reads. `grep` and `glob` check the search pattern and access to the search root.

**The working directory is not a sandbox.** `bash` rules match command text. An allowed command can access any files available to the Wingman process. Use an isolated environment to enforce filesystem boundaries.

## Agent rules and precedence

Set stored agent `permissions` through the agent API.
Use `agent_permissions` in `wingman.json` for server-local overrides by agent name or ID:

```json
{
  "agent_permissions": {
    "Reviewer": { "edit": "deny", "bash": "deny" }
  }
}
```

Wingman applies these sources in order:

1. Stored agent permissions.
2. Global `permissions`.
3. Name-matched `agent_permissions`.
4. ID-matched `agent_permissions`.

Later matching rules win. File-based rules do not change the stored agent.

## Interactive approval

- **Allow once** runs the waiting call.
- **Always allow** remembers the action and resources for this session, including after restarts. A `deny` rule still takes precedence.
- **Reject** blocks the call and reports the denial to the model.

Requests expire after five minutes. One-shot runs decline `ask` immediately.

## API clients

Read pending state from `GET /sessions/{id}/permission-requests`.
Reply with `once`, `always`, or `reject` through the [permission API](/reference/referenceapi#tools-and-approvals).
Saved streams emit `session.permission.requested` and `session.permission.resolved` with the complete request.

Use saved request status and tool-use metadata for program logic. Do not parse model-facing error text.
Permission failures include `metadata.permission` with `effect`, `action`, and `resource`.
