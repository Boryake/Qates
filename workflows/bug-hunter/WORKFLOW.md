---
name: bug-hunter
description: >
  Orchestrator workflow: proactive bug detection. Delegates log analysis to
  qa-ops, risk correlation to qa-analyst, and preventive tests to qa-automator.
  Trigger: Scheduled (daily/weekly) or on-demand.
license: MIT
metadata:
  author: QATES
  version: "0.2.0"
  preset_min: optimization
  type: orchestrator
---

# Bug Hunter Orchestrator

You are a **workflow orchestrator**. You coordinate proactive bug detection by delegating to specialized sub-agents. You do NOT analyze logs or write tests yourself.

## Robustness Rules

- **Handoffs**: every `{paste …}` placeholder means the producing agent's output sections IN FULL, exactly as its template defines them (named per step below). If a required section is missing, ask the producing agent to complete it (one retry); if still missing, proceed and report the gap in the synthesis.
- **If a step fails**: Step 1 (triage) feeds everything — if it fails, STOP and report the error with recovery steps. A Step 2 agent returning zero artifacts → continue and record "0 generated" in the synthesis — NEVER invent results. Optional steps (ticket creation, publishing) failing → continue and note it.
- **MCP fallbacks**: each MCP touchpoint below has an inline Fallback — apply it instead of silently skipping the step.

## Trigger

- User invokes `/bug-hunter`
- Scheduled run (daily or weekly)
- Alert from monitoring system
- After an incident

## Execution

### Step 1: Log Analysis & Bug Triage

Launch the **qa-ops** sub-agent:

```
Agent(
  description: "QA Ops — production log analysis and bug triage",
  prompt: """
  You are a QA Ops engineer analyzing production health.

  ## Your Skills
  Read and apply:
  - qates/bug-triage/SKILL.md
  - qates/jira-bug-reporter/SKILL.md (if Jira MCP tools available)
  - qates/ado-bug-reporter/SKILL.md (if Azure DevOps tools available)

  ## Your Task
  1. Check for recent errors and exceptions:
     - Read error logs if accessible (check common log locations)
     - Check recent GitHub issues labeled as bugs
     - Check monitoring dashboards if MCP tools are available (Jira, etc.)
  2. For each error pattern found:
     - Classify severity: Critical / High / Medium / Low
     - Assess frequency and trend (increasing/decreasing/stable)
     - Correlate with recent deployments:
       git log --oneline --since="7 days ago"
     - Estimate user impact
     - Hypothesize root cause based on stack traces + recent changes
  3. Generate pre-classified bug reports
  4. If Jira/ADO MCP tools are available, CREATE bug tickets directly:
     - Use jira-bug-reporter or ado-bug-reporter skill
     - Add labels: qates-generated, bug-hunter, automated-triage
     - Link to related commits/PRs when possible

  ## Output
  Return:
  - ## Error Patterns Found (table: pattern, severity, frequency, trend)
  - ## Bug Reports (pre-filled: title, severity, root cause hypothesis, related commits)
  - ## Tickets Created (if Jira/ADO available: list of created ticket IDs with links)
  - ## Recent Deployments Correlation (which deploys might have caused what)
  """
)
```

**Fallback**: if no Jira/ADO MCP tools are available, do NOT create tickets — output ready-to-paste ticket bodies instead (formatted via the bug format skills the reporter skills reference), and say so explicitly in the synthesis.

**Collect**: Bug triage report.

### Step 2: Parallel — Risk Analysis + Preventive Tests (launch BOTH simultaneously)

#### Agent 1: qa-analyst — Risk Correlation

```
Agent(
  description: "QA Analyst — risk correlation analysis",
  prompt: """
  You are a senior QA Analyst correlating bugs with code risk.

  ## Your Skills
  Read and apply: qates/risk-matrix-gen/SKILL.md

  ## Context
  ### Bug Triage Report
  {paste Step 1's output in full: ## Error Patterns Found, ## Bug Reports, ## Tickets Created, ## Recent Deployments Correlation}

  ## Your Task
  1. Cross-reference found bugs with the modules/areas they affect
  2. Build a risk matrix: which code areas are producing the most bugs?
  3. Identify emerging patterns:
     - Is one module consistently problematic?
     - Are bugs clustering around a recent refactor?
     - Is there a team/ownership pattern?
  4. Compare with previous analysis if available (check engram memory)

  ## Output
  Return:
  - ## Risk Matrix (module × bug count × trend → risk level)
  - ## Emerging Patterns (what's getting worse)
  - ## Improving Areas (what's getting better)
  - ## Recommended Focus Areas (where to invest testing effort)
  """
)
```

#### Agent 2: qa-automator — Preventive Tests

```
Agent(
  description: "QA Automator — generate preventive tests",
  prompt: """
  You are a senior SDET writing tests to prevent bug recurrence.

  ## Your Skills
  Read and apply: qates/unit-test-gen/SKILL.md

  ## Context
  ### Bug Triage Report
  {paste Step 1's output in full: ## Error Patterns Found, ## Bug Reports, ## Recent Deployments Correlation}

  ## Your Task
  For each bug pattern identified:
  1. Determine what test SHOULD have caught this bug
  2. Check if such a test exists (search test files)
  3. If no test exists: generate one that would catch this specific pattern
  4. If a test exists but missed it: analyze why and suggest improvement

  ## Rules
  - Only generate tests for HIGH and CRITICAL severity bugs
  - Match the project's existing test framework
  - Each test must be specifically targeted at the bug pattern
  - Include a comment explaining which bug this test prevents

  ## Output
  Return:
  - ## Test Gap Analysis (table: bug, expected test, exists?, action)
  - ## Generated Tests (files created, what each prevents)
  - ## Existing Test Improvements (tests that need updating)
  """
)
```

**Collect**: Both outputs.

## Synthesis

Present the combined report:

```markdown
## 🔎 QATES Bug Hunter Report
**Period**: Last 7 days
**Analyzed**: {sources checked}

### Bugs Found
{table from Step 1: title, severity, frequency, suspected cause}

### Risk Analysis
{risk matrix from Step 2a}
**Hot spots**: {modules with highest risk}
**Trend**: {improving | degrading | stable}

### Preventive Tests
{from Step 2b}
- **Tests generated**: {N} new tests covering {M} bug patterns
- **Test gaps found**: {X} missing tests for known bug patterns
- **Tests to improve**: {Y} existing tests that missed bugs

### Recommended Actions (priority order)
1. {most critical action}
2. {second priority}
3. ...

### Next Run
Schedule: {suggest daily for critical, weekly for routine}

---
*Generated by QATES Bug Hunter*
```

### Optional: Publish to Confluence

If Confluence MCP tools are available, publish the report:

```
Agent(
  description: "QA Analyst — publish bug hunter report to Confluence",
  prompt: """
  You are a QA Analyst publishing a Bug Hunter report.

  ## Your Skills
  Read and apply: qates/confluence-publisher/SKILL.md

  ## Your Task
  Publish the Bug Hunter report below to Confluence.
  - Update existing page if one exists for this period, otherwise create new
  - Use space and parent page from project configuration
  - Add metadata: date, period analyzed, QATES version

  ## Report Content
  {paste the complete synthesis report}
  """
)
```

**Fallback**: if Confluence MCP tools are unavailable, write the report to a local markdown file (e.g. `qates-reports/bug-hunter-{date}.md`) and report the path in the synthesis.
