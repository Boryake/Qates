---
name: smoke-test-gen
description: >
  Generates post-deployment smoke test suites covering critical user paths.
  Fast execution (<5min), binary pass/fail results for deployment validation.
  Trigger: When a deployment needs quick validation of critical paths.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops
  phase: release
---

# Smoke Test Generator

## When to Use

- After a deployment to any environment (staging, production)
- When setting up deployment validation gates in CI/CD
- User asks to "create smoke tests" or "validate deployment"
- A release pipeline needs a quick health check suite

## Critical Rules

1. Smoke tests must complete in **under 5 minutes** total
2. Each test produces a **binary pass/fail** result — no ambiguity
3. Cover only **critical user paths** (login, core CRUD, payment, etc.)
4. Tests must be **environment-agnostic** — use config for URLs and credentials
5. Zero external test data dependencies — tests create what they need, clean up after
6. NEVER test edge cases or negative scenarios — that belongs to regression suites
7. Tests must be **idempotent** — safe to run multiple times without side effects
8. Fail **fast**: first critical failure should abort the suite with a clear signal

## Workflow

1. **Identify** critical user paths from the application (auth, core features, integrations)
2. **Prioritize** by business impact — highest revenue/user-facing paths first
3. **Generate** one smoke test per critical path with minimal steps
4. **Configure** environment variables for target URL, credentials, timeouts
5. **Add** health check endpoints (API liveness, DB connectivity, external services)
6. **Wire** pass/fail exit codes for CI/CD gate integration

## Validation (MANDATORY)

After writing test files, you MUST run them:

1. Detect the test runner from `package.json` scripts, `Makefile`, or framework defaults
2. Run ONLY the generated test files (not the full suite)
3. If tests fail: read the error, fix the test, re-run
4. Report: X passed, Y failed, Z skipped

Never deliver tests you haven't run. A test that doesn't execute is not a test.

## Output Format

```
smoke-tests/
├── config/
│   └── environments.ts          # URL, credentials, timeouts per environment
├── tests/
│   ├── health-check.smoke.ts    # API/service liveness checks
│   ├── auth.smoke.ts            # Login/logout/session validation
│   ├── [core-feature].smoke.ts  # One file per critical path
│   └── ...
├── reporter/
│   └── smoke-reporter.ts        # Binary pass/fail summary output
└── run-smoke.sh                 # Entry point with exit code propagation
```

## Test Structure

```
// Each smoke test follows this structure:

// 1. Health check — is the service alive?
test("API responds with 200 on /health")

// 2. Authentication — can users log in?
test("User can authenticate and receive a valid session")

// 3. Core path — does the primary feature work?
test("[Feature] completes the happy path end-to-end")

// 4. Data integrity — does the response look correct?
test("[Feature] returns expected data shape")
```

## CI/CD Integration

```bash
# Exit code contract:
# 0 = all smoke tests passed → deployment is healthy
# 1 = one or more smoke tests failed → rollback or alert

npm run smoke -- --env=production --timeout=300000
echo "Exit code: $?"
```
