---
name: jira-bug-reporter
description: >
  Creates structured bug tickets in Jira from QA findings, with reproducible steps,
  severity classification, evidence, and traceability links.
  Trigger: When a bug is found during testing and needs to be reported to Jira.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops
  phase: release
---

# Jira Bug Reporter

## When to Use

- A bug is discovered during manual or automated testing
- User asks to "report this bug", "create a Jira ticket for this", or "file a defect"
- Automated test failures need to be escalated as bug tickets
- Production incidents need formal bug tracking

## Critical Rules

1. ALWAYS use `jira_create_issue` MCP tool — never just output markdown and ask the user to copy it
2. Every bug MUST have: summary, description with repro steps, expected vs actual, severity, priority
3. Apply labels `qates-generated` and `automated-bug` to every created ticket
4. Include environment details: browser, OS, API version, deployment version
5. NEVER create duplicate bugs — search first using `jira_search` with JQL for similar open issues
6. Link to the parent story or feature ticket when the relationship is known
7. Severity and priority are SEPARATE fields — severity is user impact, priority is fix urgency
8. If evidence exists (logs, screenshots, HAR files), reference file paths or attach via description
9. Write summaries that are searchable: `[Component] Brief description of the defect`
10. Repro steps must be numbered, specific, and executable by any team member
11. Apply the `format-mirror` skill BEFORE creating or updating any ticket; fall back to the default format skill only if mirroring finds nothing to mirror

## Severity Classification

| Severity | Criteria |
|----------|----------|
| **Blocker** | Complete feature broken, no workaround, blocks release |
| **Critical** | Core functionality broken, data loss, security issue |
| **Major** | Feature partially broken, workaround exists but painful |
| **Minor** | Edge case, cosmetic issue, minor UX degradation |
| **Trivial** | Typo, alignment, does not affect functionality |

## Workflow

1. **Check for duplicates** using `jira_search`:
   - JQL: `project = [PROJECT] AND type = Bug AND status != Done AND text ~ "[key symptom]"`
   - If a similar open bug exists, add a comment to it instead of creating a new one
2. **Determine the target project and issue type**:
   - Use the project key from the related story, or ask the user
   - Issue type: Bug (or Sub-bug if filing under a parent)
3. **Construct the bug ticket** with structured fields:
   - Summary: `[Component] Clear, searchable defect title`
   - Description: Full structured template (see Output Template below)
   - Priority: Based on business impact and urgency
   - Severity: Based on user impact classification
   - Labels: `qates-generated`, `automated-bug`
   - Components: Match the affected component
   - Fix Version: Set to current version if regression, leave empty otherwise
4. **Create the issue** using `jira_create_issue`
5. **Link to related tickets** using `jira_create_issue_link`:
   - Link type "is caused by" or "relates to" for the parent story
   - Link type "duplicates" if partially overlapping with another bug
6. **Confirm creation** — report the new ticket key and URL to the user

## Output Template

**Do NOT hardcode the description template here.** Format selection is delegated to the `format-mirror` skill, which resolves in this order:

1. Project override — `.qates/templates/bug.md`
2. User override — `~/.qates/templates/bug.md`
3. Mirror from 2–3 recently-closed bugs in the same Jira project (mandatory in Acceleration+)
4. Fallback — `bug-format-incident-style` if mirrored bugs show SEV levels / postmortem links; `bug-format-default` otherwise

Always call `format-mirror` BEFORE drafting. Severity field name, priority vocabulary, summary prefix convention, and required labels are instance-specific — do not assume.

Provenance requirement: after creating each bug, append a one-line note to your output (`Format source: mirrored-from-PROJ-1234` / `project-override` / `default-template-incident`).

## After Creation

Once the ticket is created, output a confirmation:

```markdown
## Bug Reported

**Ticket**: [PROJECT-123](link)
**Summary**: [Title]
**Severity**: [Severity]
**Priority**: [Priority]
**Linked to**: [Parent story key if linked]
```
