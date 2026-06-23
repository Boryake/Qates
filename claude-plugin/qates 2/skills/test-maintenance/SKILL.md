---
name: test-maintenance
description: >
  Self-healing test maintenance: updates broken selectors, adapts to contract
  changes, fixes flaky tests, removes dead tests, and optimizes suite execution time.
  Trigger: When tests fail due to staleness, flakiness, or need optimization.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops
  phase: release
---

# Test Maintenance

## When to Use

- Tests fail after UI changes (broken selectors, changed layouts)
- API contract changes break integration/e2e tests
- Flaky tests cause unreliable CI pipelines
- Test suite execution time has grown beyond acceptable thresholds
- Dead tests accumulate (testing removed features or unreachable code)
- User asks to "fix broken tests" or "clean up the test suite"

## Critical Rules

1. **Diagnose before fixing** — understand WHY a test broke before changing it
2. Broken selectors: update to **resilient selectors** (data-testid > role > CSS)
3. Flaky tests: identify the **root cause** (timing, shared state, network) — do NOT just add retries
4. Dead tests: verify the feature is truly removed before deleting — check feature flags
5. NEVER delete a test without confirming its coverage is handled elsewhere
6. Contract changes: update test expectations to match the **new contract**, not the old one
7. Optimize execution: parallelize, reduce setup/teardown, remove redundant tests
8. Every fix must include a **brief comment** explaining what changed and why

## Workflow

1. **Collect** test failure data — CI logs, error messages, failure frequency
2. **Categorize** each failure:
   - Broken selector (UI changed)
   - Contract mismatch (API response changed)
   - Flaky (intermittent, timing-dependent)
   - Dead (feature removed, code unreachable)
   - Slow (exceeds time budget)
3. **Fix** by category using the strategies below
4. **Verify** fixes pass consistently (run 3x for flaky test fixes)
5. **Report** what was fixed, deleted, or optimized

## Fix Strategies

### Broken Selectors
```
// BEFORE (brittle)
page.locator('.btn-primary.mt-4.submit')

// AFTER (resilient)
page.getByTestId('submit-button')
// or
page.getByRole('button', { name: 'Submit' })
```

### Flaky Tests
```
// Root cause: race condition
// FIX: Wait for specific condition, not arbitrary timeout

// BEFORE
await page.waitForTimeout(3000);

// AFTER
await page.waitForSelector('[data-testid="results-loaded"]');
```

### Dead Test Detection
```
Indicators of dead tests:
- Tests for features behind permanently-off feature flags
- Tests for deleted API endpoints (404 in contract)
- Tests for components no longer in the render tree
- Tests that have been skipped (.skip) for 30+ days
```

### Suite Optimization
```
Optimization targets:
- Shared setup: extract common fixtures, reduce per-test DB seeding
- Parallelization: ensure tests have no shared mutable state
- Redundancy: merge tests that verify the same behavior differently
- Scope: move slow e2e checks to faster integration layer where possible
```

## Output Format

```markdown
## Test Maintenance Report

**Suite**: [Test suite name]
**Total failures analyzed**: [N]
**Date**: [YYYY-MM-DD]

### Fixes Applied
| Test File | Issue Type | Action | Details |
|-----------|-----------|--------|---------|
| [file] | Broken selector | Updated | Changed to data-testid |
| [file] | Flaky | Fixed | Replaced timeout with waitFor |
| [file] | Dead | Removed | Feature deleted in v2.3 |
| [file] | Slow | Optimized | Shared setup, -40s |

### Suite Health
- **Before**: [X] passing, [Y] failing, [Z] skipped — [T] total time
- **After**: [X] passing, [Y] failing, [Z] skipped — [T] total time
- **Tests removed**: [N] (dead/redundant)
- **Execution time delta**: [+/- seconds]
```
