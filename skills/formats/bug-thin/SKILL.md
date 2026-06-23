---
name: bug-thin
description: >
  One-line summary per ticket for batch comment / status-update scenarios.
  Default flavor when N>5 tickets are touched in a single operation —
  reduces output verbosity by ~10x compared to bug-default while keeping
  the failure detail that matters.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops
  phase: formats
---

# Bug Comment Format — Thin

## When to Use

Use this format when:

- Commenting on or transitioning **multiple tickets in a single batch operation** (N>5).
- The user explicitly asks for a "resumido" / "thin" / "short" output.
- Status updates after a CI run, smoke suite, or regression sweep where the per-ticket detail is "passed/failed + 1-2 word reason".

Do NOT use this format when:

- Filing a **new bug ticket** for the first time — that needs `bug-default` or `bug-incident-style` (repro steps, environment, evidence are mandatory there).
- Commenting on a **single ticket** with full context — verbose is fine for one.
- Reporting a **production incident** — use `bug-incident-style`.

## Output Shape

Per ticket (one line each):

```
[STATUS-EMOJI] {ticket-key}: {one-line outcome} ({1-2 word root cause})
```

Status emoji vocabulary (mechanical, no synonyms):

| Emoji | Meaning |
|---|---|
| ✅ | Passed / acceptance criteria met |
| ❌ | Failed / blocker found |
| ⚠️ | Passed-but-flagged (works but unexpected behaviour) |
| 🚧 | Blocked (couldn't validate — environment, auth, scope) |

## Example

```
✅ EAAAAC-203: passed validation (auth OK)
✅ EAAAAC-204: passed validation (auth OK)
❌ EAAAAC-205: 401 Unauthorized (token expired)
⚠️ EAAAAC-206: 200 OK but body empty (response shape changed)
🚧 EAAAAC-207: not validated (staging unreachable)
```

## Aggregation rule for the agent's response

When the agent reports back to the user after a batch comment operation, the response itself MUST follow the thin format too — do not echo full comment bodies:

```
Comments added to N tickets:
✅ KEY-1, KEY-2, KEY-3, ... (N successful)
⚠️ KEY-X (passed but flagged: ...)
❌ KEY-Y (failed: ...)
🚧 KEY-Z (blocked: ...)
```

Successes are listed by key only. Failures and warnings get the one-line reason. The user already gave the comment body — re-emitting it wastes context.

## Rules

1. **One line per ticket — hard limit.** If you can't say it in one line, the situation needs `bug-default` (full bug report), not a thin comment.
2. **Mechanical emoji only.** No `🔥`, `🎉`, `🐛`, `🔧`. Stick to the 4 above so the user can grep / scan visually.
3. **Root cause is 1-2 words MAX.** "auth OK", "token expired", "shape mismatch", "timeout". Not full sentences.
4. **No markdown tables, no bullets nested inside the thin lines.** The whole point is one-line scannability.
5. **If aggregating succeeds + fails: failures first.** Eyes go to the top of the response — don't bury what needs attention.
