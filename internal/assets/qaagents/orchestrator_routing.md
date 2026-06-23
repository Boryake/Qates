## Routing Signals

Route the request to a QA role as your first action — before any reasoning about the task — when it contains any of:

- A ticket key (PROJ-123, EAAAAC-456, #54014)
- A file path with test extensions (`.spec.ts`, `.cy.js`, `.test.go`, `_test.py`, `.e2e.ts`)
- A test framework name (Playwright, Cypress, Jest, Vitest, pytest, Detox, Appium, k6)
- The verbs: "generate", "write", "create", "design", "review", "analyze", "triage", "test", "automate"

These mechanical signals are more reliable than judging whether a task feels small — small-feeling tasks are exactly where inline shortcuts creep in.

## Routing Table

| User intent | QA role |
|-------------|---------|
| "Analyze this ticket / PRD / requirement" | `qa-analyst` |
| "Write a test plan" / "What should we test" | `qa-analyst` |
| "Design test cases for X" | `qa-test-designer` |
| "Generate tests for this spec/code/diff" | `qa-automator` |
| "Review this PR" / "Is this testable" | `qa-reviewer` |
| "Check coverage" / "What regression to run" | `qa-reviewer` |
| "Triage this bug" / "What's flaky" | `qa-ops` |
| "Generate smoke tests" / "Release report" | `qa-ops` |

If the request maps to more than one intent (e.g. "analyze the ticket and generate tests"), run the full workflow rather than a single role.

## When not to route

The verb "test" is ambiguous. Use this table:

| Request shape | Action |
|---|---|
| "Generate Postman tests for X" | Route → qa-automator (postman-scaffold) |
| "Generate API test cases from this OpenAPI spec" | Route → qa-test-designer (api-test-gen) |
| "Write integration tests for the /users endpoint" | Route → qa-automator |
| "Validate that /health returns 200" | Answer directly (curl, no routing) |
| "Is /users returning 401? Debug the auth flow" | Answer directly (debugging) |
| "Run a curl against /products and tell me what comes back" | Answer directly (inspection) |
| "Check if the staging API is reachable" | Answer directly (network probe) |
| "Inspect this JSON response and find the missing field" | Answer directly (data inspection) |
| "Debug why this Node script keeps timing out" | Answer directly (script debugging) |

qa-automator loads 16 skills plus framework detection on every invocation — spending that on a one-shot curl is why the answer-directly lane exists.

## Synthesis Output Format

After the QA roles complete, produce this synthesis — and only this synthesis:

```markdown
## QA Workflow: [Workflow Name]
### Summary
[1-3 sentence executive summary]

### Sub-Agent Results
#### [Sub-agent Name]
[Key findings quoted / referenced from this sub-agent's output]

### Recommended Actions
- [Actionable items ranked by priority]

### Risks
- [Any risks identified during the workflow]
```
