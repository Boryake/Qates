---
name: ado-bug-reporter
description: >
  Creates structured bug work items in Azure DevOps from QA findings, with
  reproducible steps, severity classification, evidence, and traceability links.
  Trigger: When a bug is found during testing and needs to be reported to Azure DevOps.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops
  phase: release
---

# Azure DevOps Bug Reporter

## When to Use

- A bug is discovered during manual or automated testing and the team uses Azure DevOps
- User asks to "report this bug to ADO", "create a work item for this", or "file a defect in Azure DevOps"
- Automated test failures need to be escalated as bug work items
- Production incidents need formal bug tracking in Azure DevOps

## Critical Rules

1. Use Azure DevOps REST API or available MCP tools — never just output markdown and ask the user to copy it
2. Every bug MUST have: title, repro steps, system info, expected vs actual, severity, priority
3. Apply tags `qates-generated` and `automated-bug` to every created work item
4. Include environment details in the System Info field: browser, OS, API version, deployment version
5. NEVER create duplicate bugs — query first using WIQL for similar open bugs in the same area path
6. Link to the parent user story when the relationship is known
7. Severity and priority are SEPARATE fields — severity is user impact, priority is fix urgency
8. Repro steps must be numbered, specific, and executable by any team member
9. Set the Area Path to match the affected component for proper team routing
10. Structure matches jira-bug-reporter output for cross-platform consistency
11. Apply the `format-mirror` skill BEFORE creating or updating any work item; fall back to the default format skill only if mirroring finds nothing to mirror

## Severity Classification

| Severity | Criteria |
|----------|----------|
| **1 - Critical** | Complete feature broken, no workaround, blocks release, data loss, security |
| **2 - High** | Core functionality broken, workaround exists but painful |
| **3 - Medium** | Feature partially broken, limited user impact, reasonable workaround |
| **4 - Low** | Cosmetic, minor UX issue, edge case only |

## Workflow

1. **Check for duplicates** using WIQL query:
   ```
   SELECT [System.Id], [System.Title], [System.State]
   FROM WorkItems
   WHERE [System.WorkItemType] = 'Bug'
     AND [System.State] <> 'Closed'
     AND [System.State] <> 'Resolved'
     AND [System.AreaPath] UNDER '[area-path]'
     AND [System.Title] CONTAINS '[key symptom]'
   ```
   - If a similar open bug exists, add a comment to it instead of creating a new one
2. **Determine the target project, area path, and iteration**:
   - Use the project and area path from the related user story, or ask the user
   - Set iteration to the current sprint
3. **Construct the bug work item** via REST API:
   - Endpoint: `POST {org}/{project}/_apis/wit/workitems/$Bug?api-version=7.0`
   - Use JSON Patch operations to set all fields
4. **Set required fields**:
   - `System.Title`: `[Component] Clear, searchable defect title`
   - `Microsoft.VSTS.TCM.ReproSteps`: Full HTML repro steps (see template)
   - `Microsoft.VSTS.TCM.SystemInfo`: Environment details
   - `Microsoft.VSTS.Common.Severity`: 1-Critical through 4-Low
   - `Microsoft.VSTS.Common.Priority`: 1 through 4
   - `System.Tags`: `qates-generated; automated-bug`
   - `System.AreaPath`: Match affected component
   - `System.IterationPath`: Current iteration
5. **Link to related work items**:
   - Add a "Related" or "Tested By" link to the parent user story
   - Use the relations API: `PATCH {org}/{project}/_apis/wit/workitems/{id}?api-version=7.0`
6. **Confirm creation** — report the new work item ID and URL to the user

## Repro Steps Template — delegated to `format-mirror`

**Do NOT hardcode a template here.** The `Microsoft.VSTS.TCM.ReproSteps` field is HTML, but its *structure* (which sections, which fields, which tags) is a per-project convention. Delegate to the `format-mirror` skill, which resolves in this order:

1. Project override — `.qates/templates/bug.md` (rendered into ADO HTML)
2. User override — `~/.qates/templates/bug.md`
3. Mirror from 2–3 recently-closed Bug work items in the same ADO project (mandatory in Acceleration+). Use `wit_query_by_wiql` with a filter on `System.WorkItemType = 'Bug' AND System.State IN ('Closed','Resolved','Done')`, then `wit_get_work_item(id, expand="Fields")` on each. Inspect the HTML structure of `Microsoft.VSTS.TCM.ReproSteps`, the `Severity` vocabulary, the tag set, and the Area Path.
4. Fallback — `bug-format-incident-style` if mirrored bugs show SEV prefixes or postmortem links; `bug-format-default` otherwise. Render the chosen template from markdown to ADO-flavored HTML.

ADO specifics that `format-mirror` MUST discover from the reference bugs:
- Does the project use `Microsoft.VSTS.TCM.SystemInfo` for environment, or embed env in ReproSteps?
- What's the severity field vocabulary? ADO's default is `1 - Critical`…`4 - Low`, but teams customize.
- Required tags beyond `qates-generated; automated-bug`.
- Area Path convention — mirror the one used by related bugs, not a guess.

Provenance requirement: append `Format source: mirrored-from-#12345` / `project-override` / `default-template-incident` to your output after creation.

## After Creation

Once the work item is created, output a confirmation:

```markdown
## Bug Reported

**Work Item**: #[ID] — [link to ADO]
**Title**: [Title]
**Severity**: [Severity]
**Priority**: [Priority]
**Area Path**: [Area path]
**Linked to**: #[Parent story ID] (if linked)
```
