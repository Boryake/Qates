---
name: coverage-analyzer
description: >
  Analyzes test coverage gaps, distinguishes meaningful coverage from
  incidental coverage, and suggests specific missing tests. Goes beyond
  line/branch percentages to evaluate whether tests actually verify behavior.
  Trigger: When reviewing test quality, coverage reports, or identifying untested areas.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-reviewer
  phase: testing
---

# Test Coverage Analyzer

## When to Use

- Coverage report shows gaps or suspicious 100% coverage
- New feature merged without adequate test coverage
- Reviewing overall test health before a release
- Refactoring requires understanding which code is truly tested vs incidentally executed
- Team wants to prioritize test writing efforts

## Critical Rules

1. Line coverage is a STARTING POINT, not a goal — 100% line coverage with no assertions is 0% real coverage
2. ALWAYS distinguish meaningful coverage (code executed AND behavior verified) from incidental coverage (code executed as a side effect, no assertion)
3. Mutation testing results trump line coverage when available — survived mutants are the real gaps
4. Prioritize coverage of business-critical paths over utility code
5. Missing NEGATIVE tests (error handling, edge cases) are more dangerous than missing happy paths
6. Never recommend "add tests to increase coverage" — recommend "add tests to verify [specific behavior]"
7. Test quality > test quantity — one precise assertion beats five vague ones

## Coverage Tiers

```
TIER 1 — Meaningful Coverage (code verified by assertions)
  Tests execute the code AND assert on its output/behavior.
  This is real coverage. Aim for this everywhere critical.

TIER 2 — Structural Coverage (code executed, not directly asserted)
  Tests execute the code path as a side effect of testing something else.
  Common in integration tests. Useful but fragile — may break silently.

TIER 3 — Incidental Coverage (code touched but never the test target)
  Coverage report says "covered" but no test specifically targets this code.
  Examples: middleware hit during API tests, constructors called in setup.
  This coverage provides FALSE CONFIDENCE — treat as uncovered.

TIER 0 — Uncovered (no test reaches this code)
  Honest gap. At least you know it is untested.
  Prioritize by risk, not by coverage percentage goal.
```

## Workflow

1. **Collect** coverage data:
   - Line/branch coverage reports
   - Mutation testing results (if available)
   - Test execution logs
2. **Classify** covered code by tier:
   - Map assertions to the code they actually verify (Tier 1)
   - Identify code executed without corresponding assertions (Tier 2/3)
   - List truly uncovered code (Tier 0)
3. **Analyze** gaps by risk:
   - Business criticality of the uncovered/poorly-covered area
   - Defect history in the area
   - Code complexity (cyclomatic, cognitive)
   - Change frequency (frequently changed + poorly tested = high risk)
4. **Recommend** specific tests to write:
   - Name the exact behavior to verify, not just "add test for file X"
   - Prioritize by risk score
   - Include test type recommendation (unit/integration/e2e)
5. **Report** findings with actionable output

## Analysis Checklist

```
HAPPY PATH COVERAGE
  □ Each public function/method has at least one success-path test
  □ Each user-facing workflow has an end-to-end test
  □ Each API endpoint has a 2xx response test

ERROR HANDLING COVERAGE
  □ Each try/catch block has a test triggering the catch path
  □ Each validation rule has a test with invalid input
  □ Each error response code (4xx, 5xx) is tested
  □ Timeout and retry logic is tested

BOUNDARY COVERAGE
  □ Numeric fields: 0, 1, max, max+1, negative
  □ String fields: empty, null, max length, special characters
  □ Collections: empty, one item, many items, duplicate items
  □ Date fields: epoch, now, far future, leap year, DST transitions

INTEGRATION COVERAGE
  □ Each external dependency has contract/integration tests
  □ Database operations: CRUD + concurrent access + constraint violations
  □ Message queue: publish, consume, retry, dead letter
  □ Cache: hit, miss, invalidation, expiry

STATE COVERAGE
  □ Each state transition has a test
  □ Invalid state transitions are tested (should fail gracefully)
  □ Concurrent state modifications are tested
```

## Output Format

```markdown
## Coverage Analysis Report

### Summary
| Metric | Value |
|--------|-------|
| Line coverage | [X%] |
| Branch coverage | [X%] |
| Meaningful coverage (Tier 1) | [X%] |
| Incidental coverage (Tier 2+3) | [X%] |
| Mutation score (if available) | [X%] |

### Critical Gaps (ordered by risk)
| ID | Module/File | Gap Description | Risk | Tier | Priority |
|----|-------------|----------------|------|------|----------|
| GAP-001 | [path] | [what behavior is unverified] | [H/M/L] | [0/2/3] | [P1-P4] |

### Recommended Tests
| ID | Gap ID | Test Description | Type | Behavior to Verify | Est. Effort |
|----|--------|-----------------|------|-------------------|-------------|
| TEST-001 | GAP-001 | [specific test to write] | [unit/integration/e2e] | [exact assertion] | [S/M/L] |

### Incidental Coverage Warnings
| File | Lines | Reason | Risk if Broken Silently |
|------|-------|--------|------------------------|
| [path] | [range] | [why it is only incidental] | [impact] |

### Coverage Health Score
| Category | Score (1-5) | Notes |
|----------|-------------|-------|
| Happy path | [score] | [notes] |
| Error handling | [score] | [notes] |
| Boundaries | [score] | [notes] |
| Integration | [score] | [notes] |
| State transitions | [score] | [notes] |
| **Overall** | **[avg]** | |
```
