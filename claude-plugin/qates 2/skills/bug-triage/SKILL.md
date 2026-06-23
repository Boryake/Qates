---
name: bug-triage
description: >
  Analyzes bug reports and error logs, classifies severity, suggests root cause,
  and correlates with recent changes for faster resolution.
  Trigger: When bug reports or production errors need triage and classification.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops
  phase: release
---

# Bug Triage

## When to Use

- New bug reports come in from users or monitoring
- Production error logs spike after a deployment
- User asks to "triage this bug" or "classify this error"
- Incident response needs quick root cause correlation

## Critical Rules

1. Every bug gets a **severity classification**: Critical / High / Medium / Low
2. Severity is based on **user impact and scope**, not technical complexity
3. Always **correlate with recent changes** — check commits, PRs, and deploys in the last 72h
4. Suggest a **root cause hypothesis** with evidence, not guesses
5. Include **reproduction steps** if derivable from the report or logs
6. NEVER downgrade severity without explicit justification
7. Critical bugs must include an **immediate mitigation** suggestion (rollback, feature flag, hotfix)
8. Tag with **affected component/service** for routing to the right team

## Severity Classification

| Severity | Criteria | Response Time |
|----------|----------|---------------|
| **Critical** | Data loss, security breach, complete service outage, payment failure | Immediate (< 1h) |
| **High** | Core feature broken for many users, significant degradation, no workaround | Same day (< 4h) |
| **Medium** | Feature partially broken, workaround exists, limited user impact | Next sprint |
| **Low** | Cosmetic, minor UX issue, affects edge cases only | Backlog |

## Workflow

1. **Parse** the bug report or error log — extract symptoms, affected users, frequency
2. **Classify** severity using the matrix above
3. **Correlate** with recent changes:
   - Git log for the last 72 hours
   - Recent deployments and feature flag changes
   - Similar past bugs (search by error message, component, stack trace)
4. **Hypothesize** root cause with supporting evidence
5. **Suggest** next steps: reproduction, mitigation, or fix approach
6. **Route** to the appropriate team/owner based on affected component

## Output Template

```markdown
## Bug Triage Report

**Title**: [Concise description of the bug]
**Severity**: [Critical | High | Medium | Low]
**Affected Component**: [Service/module name]
**Affected Users**: [Scope: all users / specific segment / percentage]
**First Detected**: [Timestamp or report date]

### Symptoms
- [Observable behavior from the report or logs]

### Reproduction Steps
1. [Step derived from report/logs]
2. [Step]
3. [Expected vs actual result]

### Root Cause Hypothesis
[Hypothesis with evidence — link to commit, PR, or config change]

### Correlated Changes (last 72h)
- [commit/PR] — [description] — [author] — [date]

### Recommended Action
- **Immediate**: [Mitigation — rollback, feature flag, hotfix]
- **Fix**: [Suggested approach to resolve]
- **Validation**: [How to verify the fix]
```
