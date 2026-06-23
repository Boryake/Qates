---
name: regression-selector
description: >
  Analyzes code changes to select the minimal regression test subset.
  Performs impact analysis, dependency tracing, risk-based selection,
  and optimization to avoid running the full suite unnecessarily.
  Trigger: When code changes are committed and you need to determine which regression tests to run.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-reviewer
  phase: testing
---

# Regression Test Selector

## When to Use

- A pull request or commit introduces code changes that may affect existing functionality
- CI pipeline needs an optimized test subset instead of the full regression suite
- Release candidate validation requires risk-based test prioritization
- Hotfix deployment needs fast, targeted regression coverage

## Critical Rules

1. ALWAYS start with impact analysis — never select tests blindly
2. Trace dependencies BOTH directions: what the changed code affects AND what affects it
3. Include boundary tests for modules adjacent to the change, not just the changed module
4. Risk score MUST factor in: change frequency, defect history, business criticality, and code complexity
5. NEVER drop a test solely because it "passed recently" — recency is not safety
6. Include at least one smoke test per major system boundary crossed by the change
7. When in doubt, INCLUDE the test — false negatives are cheaper than escaped defects

## Workflow

1. **Collect** the changeset (files modified, added, deleted)
2. **Map** changed files to modules, components, and architectural layers
3. **Trace** dependencies:
   - Direct: functions/classes that import or call the changed code
   - Indirect: modules that depend on direct dependents (up to 2 levels)
   - Data: shared database tables, message queues, config files
   - Contract: API consumers, event subscribers
4. **Score** each candidate test by risk:
   - Change impact (how many paths through the change does the test exercise?)
   - Historical defect density of the affected area
   - Business criticality of the feature under test
   - Time since last execution
5. **Select** the minimal subset that covers all impacted paths above the risk threshold
6. **Optimize** execution order: highest risk first, fastest tests first within equal risk
7. **Validate** coverage: confirm no impacted module is left untested

## Risk Scoring Matrix

```
Risk Factor              Weight    Score (1-5)
─────────────────────────────────────────────
Change size (LOC)        0.15      1=trivial, 5=major refactor
Dependency fan-out       0.20      1=isolated, 5=widely depended on
Defect history (area)    0.20      1=stable, 5=frequent bugs
Business criticality     0.25      1=internal tooling, 5=revenue path
Code complexity (cyclo)  0.10      1=simple, 5=high cyclomatic
Last test run recency    0.10      1=today, 5=30+ days ago

Total = weighted sum → threshold ≥ 2.5 = INCLUDE
```

## Impact Analysis Categories

```
DIRECT IMPACT
  ✓ Unit tests for changed functions/methods
  ✓ Integration tests that exercise changed code paths
  ✓ Contract tests for modified API signatures

INDIRECT IMPACT
  ✓ Tests for callers of changed functions (1 level up)
  ✓ Tests for modules sharing changed data structures
  ✓ Tests for features using changed configuration

BOUNDARY IMPACT
  ✓ Smoke tests for adjacent microservices
  ✓ E2E tests crossing the changed module boundary
  ✓ Performance tests if the change affects hot paths

ALWAYS INCLUDE
  ✓ Smoke suite (critical path sanity)
  ✓ Tests that failed in the last 3 runs (flaky/unstable)
  ✓ Tests for security-sensitive code paths if auth/authz changed
```

## Output Template

```markdown
## Regression Test Selection Report

### Change Summary
| Metric | Value |
|--------|-------|
| Files changed | [count] |
| Modules impacted | [list] |
| Risk level | [Low/Medium/High/Critical] |

### Selected Tests
| ID | Test Name | Risk Score | Selection Reason | Est. Duration |
|----|-----------|------------|------------------|---------------|
| REG-001 | [test name] | [score] | [direct/indirect/boundary] | [time] |

### Coverage Validation
| Impacted Module | Covered By | Gap? |
|-----------------|------------|------|
| [module] | [test IDs] | [Yes/No] |

### Optimization Summary
- Full suite size: [N] tests, [time] estimated
- Selected subset: [M] tests, [time] estimated
- Reduction: [percentage]%
- Uncovered risk accepted: [list or "None"]
```
