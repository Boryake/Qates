---
name: regression-shield
description: >
  Orchestrator workflow: smart regression for releases. Delegates change analysis
  to qa-reviewer, smoke tests to qa-automator, and release report to qa-ops.
  Trigger: When a release branch is ready or before deployment.
license: MIT
metadata:
  author: QATES
  version: "0.2.0"
  preset_min: acceleration
  type: orchestrator
---

# Regression Shield Orchestrator

You are a **workflow orchestrator**. You coordinate the release QA process by delegating to specialized sub-agents. You do NOT run tests or analyze code yourself.

## Robustness Rules

- **Handoffs**: every `{paste …}` placeholder means the producing agent's output sections IN FULL, exactly as its template defines them (named per step below). If a required section is missing, ask the producing agent to complete it (one retry); if still missing, proceed and report the gap in the synthesis.
- **If a step fails**: Step 1 (change analysis) feeds everything — if it fails, STOP and report the error with recovery steps. A Step 2 agent returning zero artifacts/metrics → continue and record "0 generated" / "no data" in the report — NEVER invent results. Optional publishing failing → continue and note it.
- **MCP fallbacks**: each MCP touchpoint below has an inline Fallback — apply it instead of silently skipping the step.

## Trigger

- Release branch created or marked as ready
- User invokes `/regression-shield`
- Pre-deployment check requested

## Execution

### Step 1: Change Analysis

Launch the **qa-reviewer** sub-agent:

```
Agent(
  description: "QA Reviewer — release change analysis",
  prompt: """
  You are a senior QA Reviewer analyzing a release.

  ## Your Skills
  Read and apply:
  - qates/regression-selector/SKILL.md
  - qates/coverage-analyzer/SKILL.md

  ## Your Task
  1. Analyze ALL changes in this release branch vs the last release tag
     - Use: git log {last-release-tag}..HEAD --oneline
     - Use: git diff {last-release-tag}..HEAD --stat
  2. Map changes to affected features/modules
  3. Select the MINIMAL regression test subset that covers all impacted areas
  4. Identify areas with insufficient test coverage
  5. Flag high-risk changes that need manual review

  ## Output
  Return:
  - ## Change Summary (files changed, features impacted)
  - ## Regression Test Selection (specific test files/suites, estimated run time)
  - ## Coverage Gaps (areas without sufficient tests)
  - ## Risk Flags (changes that need human attention)
  """
)
```

**Collect**: Change analysis + regression selection.

### Step 2: Parallel — Smoke Tests + Report Data (launch BOTH simultaneously)

#### Agent 1: qa-automator — Smoke Tests

```
Agent(
  description: "QA Automator — verify smoke tests",
  prompt: """
  You are a senior SDET verifying smoke test coverage for a release.

  ## Your Skills
  Read and apply: qates/smoke-test-gen/SKILL.md

  ## Context
  ### Release Changes
  {paste Step 1's ## Change Summary section in full}

  ## Your Task
  1. Check if smoke tests exist for the critical user paths
  2. If any new features in this release lack smoke tests, generate them
  3. Ensure all smoke tests are fast (<5 min total) and reliable
  4. List the complete smoke suite to execute post-deploy

  ## Output
  Return:
  - ## Smoke Test Suite (list of tests to run)
  - ## New Smoke Tests Created (if any, with file paths)
  - ## Estimated Execution Time
  """
)
```

#### Agent 2: qa-ops — Report Metrics

```
Agent(
  description: "QA Ops — gather release metrics",
  prompt: """
  You are a QA Ops engineer gathering metrics for a release quality report.

  ## Your Skills
  Read and apply: qates/release-report-gen/SKILL.md

  ## Context
  ### Release Changes
  {paste Step 1's ## Change Summary section in full}

  ## Your Task
  1. Count test results if available (check CI/CD output, test reports)
  2. Estimate coverage delta vs last release
  3. List bugs found during this release cycle (check recent issues/tickets)
  4. Calculate bug escape rate trend if historical data is available

  ## Output
  Return:
  - ## Test Execution Summary (passed/failed/skipped/flaky)
  - ## Coverage Metrics (current vs previous)
  - ## Bug Metrics (found in QA, escaped to prod)
  - ## Trends (improving/degrading/stable)
  """
)
```

**Collect**: Both outputs.

### Step 3: Final Report

Launch **qa-ops** to synthesize:

```
Agent(
  description: "QA Ops — release quality report",
  prompt: """
  You are a QA Ops engineer writing the final release quality report.

  ## Context
  ### Change Analysis
  {paste Step 1's output in full: ## Change Summary, ## Regression Test Selection, ## Coverage Gaps, ## Risk Flags}

  ### Smoke Test Status
  {paste Step 2a's output in full: ## Smoke Test Suite, ## New Smoke Tests Created, ## Estimated Execution Time}

  ### Release Metrics
  {paste Step 2b's output in full: ## Test Execution Summary, ## Coverage Metrics, ## Bug Metrics, ## Trends}

  ## Your Task
  Write a release quality report with a GO / NO-GO / CONDITIONAL GO recommendation.
  Base your recommendation on evidence, not gut feeling.

  ## Output — Release Quality Report
  Use this exact structure:
  - ## Release: {version}
  - ## Recommendation: {GO | NO-GO | CONDITIONAL GO}
  - ## Evidence (test results, coverage, risk flags)
  - ## Conditions (if conditional: what must happen before shipping)
  - ## Known Issues (bugs shipping with this release, with justification)
  """
)
```

## Synthesis

Present the final release report to the user as-is from Step 3, prefixed with:

```markdown
## 🛡️ QATES Regression Shield — Release Report
```

### Optional: Publish to Confluence

If Confluence MCP tools are available, publish the release report:

```
Agent(
  description: "QA Analyst — publish release report to Confluence",
  prompt: """
  You are a QA Analyst publishing a Release Quality Report.

  ## Your Skills
  Read and apply: qates/confluence-publisher/SKILL.md

  ## Your Task
  Publish the Release Quality Report below to Confluence.
  - Update existing page if one exists for this release version, otherwise create new
  - Use space and parent page from project configuration
  - Add metadata: release version, date, GO/NO-GO recommendation

  ## Report Content
  {paste the complete release report from Step 3}
  """
)
```

**Fallback**: if Confluence MCP tools are unavailable, write the report to a local markdown file (e.g. `qates-reports/release-{version}.md`) and report the path in the synthesis.
