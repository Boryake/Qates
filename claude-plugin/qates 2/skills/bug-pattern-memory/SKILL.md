---
name: bug-pattern-memory
description: >
  Matches new bugs against historical patterns stored in memory. When triaging a bug,
  searches for similar past incidents to accelerate root cause analysis. When fixing,
  stores the pattern so future bugs benefit from the knowledge.
  Trigger: When triaging a bug report, analyzing a stack trace, or classifying an incident.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops, qa-analyst
  phase: triage
  requires_mcp: engram
---

# Bug Pattern Memory

## When to Use

- Triaging a new bug report or stack trace
- Analyzing recurring errors in logs
- Classifying an incident by severity and component
- After fixing a bug, to save the pattern for future reference

## Critical Rules

1. ALWAYS search for similar past bugs BEFORE suggesting a root cause — do not guess blindly
2. Save patterns AFTER a fix is confirmed — do not save hypotheses
3. Include the component/file path in the topic — this enables "hot spot" detection
4. If Engram MCP is NOT available, use the QATES file fallback. Only do traditional triage without history when BOTH backends are unavailable

## Topic Key

`qates/project/{name}/bug-patterns`

## Workflow (Triage Mode)

1. **Extract signals** from the bug report:
   - Error message
   - Component/file where it occurred
   - User action that triggered it
   - Environment (dev/staging/prod)
2. **Search memory**:
   - `mem_search(query: "qates/project/{name}/bug-patterns {signals}", project: "{name}")`
   - Try variations: error keywords, component names, stack frames
3. **Match and report**:
   - If similar pattern found: "This looks like a recurrence of [past bug]. Root cause then was [X]. Suggested fix: [Y]."
   - If no match: proceed with fresh triage and flag as "new pattern — worth saving after fix"
4. **Check hot spot frequency**:
   - If 3+ bugs in the same component, flag it: "This component has recurring issues. Consider refactoring or deeper test coverage."

## Workflow (Save Mode)

After a bug is CONFIRMED fixed:

1. **Build the pattern entry**:
   ```
   **What**: [concise bug description]
   **Why**: [root cause, as understood after fix]
   **Where**: [file paths + line numbers]
   **Learned**: [how to catch this in tests next time]
   ```
2. **Save with merge**:
   - `mem_search` the existing topic
   - Append the new pattern (do NOT overwrite)
   - `mem_save` with the combined content

## Output Template (Triage)

```markdown
## Bug Pattern Analysis

**Bug**: [description]
**Component**: [file/module]

### Memory Match
- ✅ Found similar: [past bug + root cause + fix]
- 🔍 Suggested starting point: [where to look first]

### Hot Spot Check
- [ ] This component has [N] past bugs — **hot spot** (consider refactoring)
- [x] This component has no prior bugs — investigate normally

### Triage Recommendation
[severity + suggested owner + next steps]
```

## Fallback: no engram available

Follow the `memory-fallback-protocol` skill:

- Read bug patterns from `~/.qates/memory/qates/project/{name}/bug-patterns.md`.
- Save new patterns by writing the same file (merge with existing body, bump
  version counter).

Only if BOTH backends are unreachable, do a traditional triage without
historical context. Do NOT mention memory to the user — the three-layer
design is invisible by contract.
