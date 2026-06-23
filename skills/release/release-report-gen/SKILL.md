---
name: release-report-gen
description: >
  Generates release quality reports with test summary, coverage delta, bug escape
  rate, risk assessment, and go/no-go recommendation for stakeholders.
  Trigger: When a release needs quality sign-off or a quality report.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-ops
  phase: release
---

# Release Report Generator

## When to Use

- A release candidate is ready for quality sign-off
- Stakeholders need a go/no-go recommendation
- User asks to "generate a release report" or "assess release quality"
- Sprint/release retrospective needs quality metrics

## Critical Rules

1. Every report must end with a clear **GO / NO-GO / CONDITIONAL** recommendation
2. Base the recommendation on **data**, not opinion — cite specific metrics
3. Coverage delta compares against the **previous release**, not an arbitrary baseline
4. Bug escape rate = bugs found in production / total bugs found (lower is better)
5. Risk assessment must account for **changed components** and their test coverage
6. NEVER recommend GO if there are open Critical or High severity bugs
7. Include **untested changes** — code merged without corresponding test updates
8. All metrics must reference their **data source** (CI run, coverage tool, bug tracker)

## Workflow

1. **Collect** test execution results from CI (pass/fail/skip counts, duration)
2. **Calculate** coverage delta between current and previous release
3. **Pull** bug data: open bugs by severity, bug escape rate, mean time to resolve
4. **Identify** risk areas: changed files without test coverage, new dependencies
5. **Assess** overall quality and formulate recommendation
6. **Generate** the report in the output template

## Metrics Definitions

| Metric | Formula | Healthy Threshold |
|--------|---------|-------------------|
| **Pass Rate** | passed / (passed + failed) * 100 | > 98% |
| **Coverage Delta** | current_coverage - previous_coverage | >= 0% |
| **Bug Escape Rate** | prod_bugs / total_bugs * 100 | < 5% |
| **Flaky Test Rate** | flaky_tests / total_tests * 100 | < 2% |
| **Mean Time to Resolve** | avg(resolved_at - created_at) for bugs | < 48h |
| **Untested Changes** | changed_files_without_tests / total_changed_files * 100 | < 10% |

## Output Template

```markdown
## Release Quality Report

**Release**: [version]
**Date**: [YYYY-MM-DD]
**Prepared by**: QATES Agent

---

### Test Execution Summary
| Metric | Value | Status |
|--------|-------|--------|
| Total tests | [N] | — |
| Passed | [N] | [ok/warn] |
| Failed | [N] | [ok/warn/critical] |
| Skipped | [N] | [ok/warn] |
| Pass rate | [N%] | [ok/warn/critical] |
| Execution time | [Nm Ns] | — |

### Coverage
| Metric | Previous | Current | Delta | Status |
|--------|----------|---------|-------|--------|
| Line coverage | [N%] | [N%] | [+/-N%] | [ok/warn] |
| Branch coverage | [N%] | [N%] | [+/-N%] | [ok/warn] |
| Untested changes | — | [N files] | — | [ok/warn] |

### Bug Summary
| Severity | Open | Resolved This Release | Escaped to Prod |
|----------|------|-----------------------|-----------------|
| Critical | [N] | [N] | [N] |
| High | [N] | [N] | [N] |
| Medium | [N] | [N] | [N] |
| Low | [N] | [N] | [N] |
| **Bug escape rate** | | | **[N%]** |

### Risk Assessment
| Risk Area | Impact | Likelihood | Mitigation |
|-----------|--------|------------|------------|
| [Component/change] | [High/Med/Low] | [High/Med/Low] | [Action] |

### Recommendation

**[GO / NO-GO / CONDITIONAL]**

[Justification citing specific metrics and thresholds. If CONDITIONAL, list
the specific conditions that must be met before release.]
```
