---
name: coverage-gap-tracker
description: >
  Tracks which areas of the codebase consistently lack test coverage across sessions.
  Builds a "coverage map" in memory that shows well-tested vs neglected modules,
  enabling the team to prioritize backfill work.
  Trigger: After coverage analysis, PR review, or when the user asks "what should we test next".
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-reviewer, qa-analyst
  phase: analysis
  requires_mcp: engram
---

# Coverage Gap Tracker

## When to Use

- After running a coverage report
- After reviewing a PR that adds new untested code
- When the user asks "what should we test next" or "where are our gaps?"
- During sprint planning for tech debt tickets

## Critical Rules

1. Coverage percentage is NOT the goal — the goal is catching high-risk untested paths
2. A well-tested auth module is more valuable than 100% coverage of dead code
3. Track BOTH "what is covered" AND "what is uncovered but high-risk"
4. Save the map as a living document — update it every time you run an analysis

## Topic Key

`qates/project/{name}/coverage-map`

## Map Structure

```
**Well covered** (safe to refactor):
- auth/* — 95%, all critical paths tested
- user-crud/* — 88%, good unit + integration coverage

**Gaps — HIGH RISK**:
- payment/checkout.ts — 30% coverage, handles money
- reports/export.ts — 0% coverage, complex logic

**Gaps — LOW RISK** (acceptable for now):
- admin/settings.ts — 0%, simple CRUD, changes rarely

**Coverage trend**:
- 2026-03-01: 62% overall
- 2026-04-01: 67% overall (+5% from auth work)
```

## Workflow

1. **Load existing map**:
   - `mem_search(query: "qates/project/{name}/coverage-map")`
   - `mem_get_observation(id)`
2. **Compare current state with saved state**:
   - What was uncovered before that is now tested? → move to "well covered"
   - What is newly added but untested? → add to "gaps"
   - What regressed? → flag prominently
3. **Re-classify by risk**:
   - Auth, payments, data integrity → HIGH risk if uncovered
   - Simple CRUD, read-only endpoints → LOW risk
   - Business logic with branches → MEDIUM risk
4. **Save updated map**:
   - Merge with existing entries
   - Update the coverage trend line
5. **Surface top 3 gaps** to the user — actionable, not overwhelming

## Output Template

```markdown
## Coverage Map Update: {name}

### Well Covered ✅
- [modules that are safe to refactor]

### HIGH RISK Gaps 🔴
1. **[module]** — [coverage %] — [why it's risky]
   → Suggested tests: [specific test cases to add]

### MEDIUM RISK Gaps 🟡
- [modules with gaps but lower impact]

### Recently Closed ✨
- [modules that moved from gap to covered this session]

### Trend
- Previous snapshot: [X%]
- Current: [Y%] ([+/- delta])
```

## Fallback: no engram available

Follow the `memory-fallback-protocol` skill:

- Read the previous coverage map from
  `~/.qates/memory/qates/project/{name}/coverage-map.md`.
- Write an updated map back to the same file (overwrite with bumped version).

Only if BOTH backends are unreachable, do a one-shot coverage analysis
without historical comparison.
