---
name: flaky-test-memory
description: >
  Tracks flaky tests across sessions. When a test fails intermittently, checks memory
  for known flakes and their root causes. Saves new flaky patterns so the team does not
  re-diagnose the same test multiple times.
  Trigger: When a test fails intermittently, when investigating CI failures, or when a test is marked as flaky.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops, qa-automator
  phase: maintenance
  requires_mcp: engram
---

# Flaky Test Memory

## When to Use

- A test fails in CI but passes locally
- A test passes on one run and fails on the next
- Investigating a CI red streak
- After a user reports "this test is flaky"
- Before marking a test with `.skip()` or `test.retry()`

## Critical Rules

1. NEVER assume a test is flaky on first failure — require at least 2 non-deterministic failures
2. Check memory BEFORE investigating — someone may have already diagnosed it
3. Save the ROOT CAUSE, not just "this is flaky" — the root cause is the value
4. Flaky tests are tech debt — include a recommendation (fix vs skip vs redesign)

## Topic Key

`qates/project/{name}/flaky-tests`

## Workflow (Detection Mode)

1. **Search memory for the failing test**:
   - `mem_search(query: "qates/project/{name}/flaky-tests {test-file-path}")`
2. **If a known flake**:
   - Surface the diagnosis: "This test is a known flake. Root cause: [X]. Workaround: [Y]. Permanent fix: [Z]."
   - Do NOT waste time re-investigating
3. **If new**:
   - Run the test 3-5 times to confirm non-determinism
   - Investigate common causes: timing, async, shared state, test order, external dependencies
4. **After diagnosis**:
   - Save the pattern with category of flakiness

## Flakiness Categories

| Category | Example |
|----------|---------|
| `timing` | Waits 500ms but operation sometimes takes 600ms |
| `async-race` | Test asserts before promise resolves |
| `shared-state` | Depends on a DB row that another test might have modified |
| `test-order` | Passes alone but fails when run after another specific test |
| `external` | Hits a real API that sometimes times out or returns 429 |
| `browser` | Selector finds stale element after a re-render |

## Workflow (Save Mode)

After diagnosing a flake:

```
mem_save(
  title: "Flaky test: {test-file}",
  type: "discovery",
  project: "{name}",
  topic_key: "qates/project/{name}/flaky-tests",
  content: "
    **What**: {test-path} is flaky due to {category}
    **Why**: [root cause in one sentence]
    **Where**: {file:line}
    **Learned**: [fix applied or workaround recommended]
  "
)
```

Then MERGE with existing entries — do not overwrite other flaky tests already tracked.

## Output Template

```markdown
## Flaky Test Analysis

**Test**: `{file}:{line}`
**Status**: 🆕 New flake | ♻️ Known flake

### Diagnosis
- **Category**: [timing | async-race | shared-state | test-order | external | browser]
- **Root cause**: [one sentence]

### Recommendation
- [ ] **Fix**: [concrete change to make the test deterministic]
- [ ] **Workaround**: [e.g. retry, increase timeout, isolate test]
- [ ] **Redesign**: [if the test is fundamentally non-testable]
```

## Fallback: no engram available

Follow the `memory-fallback-protocol` skill:

- Read known flakes from `~/.qates/memory/qates/project/{name}/flaky-tests.md`.
- Append new findings by reading, merging, and rewriting the file (bump the
  version counter; do not lose earlier diagnoses).

Only if BOTH backends are unreachable, investigate the flake from scratch
without historical context.
