---
name: testability-review
description: >
  Reviews code for testability: dependency injection, pure functions, single
  responsibility, and interface boundaries. Rates testability as High/Medium/Low
  and suggests specific, actionable improvements.
  Trigger: When reviewing code for test readiness, or before writing tests for existing code.
license: MIT
metadata:
  author: QATES
  version: "0.1.0"
  agent: qa-reviewer
  phase: development
---

# Testability Review

## When to Use

- Before writing tests for existing code — assess if the code IS testable first
- During code review to flag testability concerns early
- User asks to "review testability", "can we test this", or "why is this hard to test"
- When test coverage is low and the team wants to understand why
- After refactoring to verify testability improved

## Critical Rules

1. NEVER say code is "untestable" — say what specific change would MAKE it testable
2. Every finding must include a concrete fix, not just a diagnosis
3. Evaluate ALL five dimensions: dependency injection, pure functions, single responsibility, interface boundaries, and side effect isolation
4. Rate each dimension independently before giving an overall score
5. Prioritize findings by test impact — what blocks the most test coverage comes first
6. Consider the test type affected — unit, integration, or e2e — for each finding
7. Do NOT recommend refactoring that changes public API without flagging the breaking change risk
8. Static dependencies (singletons, global state, static methods) are the #1 testability killer — always check for them

## Workflow

1. **Scan** the code for testability anti-patterns (globals, tight coupling, hidden dependencies, side effects in constructors)
2. **Evaluate** dependency injection — are dependencies injected or created internally?
3. **Evaluate** function purity — do functions depend on or modify external state?
4. **Evaluate** single responsibility — does each unit do one thing with one reason to change?
5. **Evaluate** interface boundaries — are interactions defined by contracts/interfaces or concrete implementations?
6. **Evaluate** side effect isolation — are I/O, network, and filesystem operations isolated at the edges?
7. **Rate** each dimension as High/Medium/Low testability
8. **Calculate** overall testability rating
9. **Produce** prioritized findings with specific refactoring suggestions

## Output Template

```markdown
## Testability Review: [File/Module Name]

### Overall Rating: [High / Medium / Low]

### Dimension Scores

| Dimension | Rating | Key Finding |
|-----------|--------|-------------|
| Dependency Injection | [High/Medium/Low] | [one-line summary] |
| Pure Functions | [High/Medium/Low] | [one-line summary] |
| Single Responsibility | [High/Medium/Low] | [one-line summary] |
| Interface Boundaries | [High/Medium/Low] | [one-line summary] |
| Side Effect Isolation | [High/Medium/Low] | [one-line summary] |

### Findings (ordered by test impact)

#### FIND-001: [Short title]
- **Dimension**: [which testability dimension]
- **Severity**: [Critical / Major / Minor]
- **Location**: [file:line or function name]
- **Problem**: [what makes this hard to test]
- **Impact**: [which tests are blocked or complicated]
- **Fix**:
  ```[language]
  // Before (hard to test)
  [current code snippet]

  // After (testable)
  [refactored code snippet]
  ```
- **Breaking change**: [Yes/No — does this change the public API?]

#### FIND-002: ...

### Anti-Patterns Detected
- [ ] Global/static state dependency
- [ ] Constructor side effects (I/O, network calls)
- [ ] Hidden dependencies (new inside methods)
- [ ] God class / function doing too many things
- [ ] Concrete class dependencies instead of interfaces
- [ ] Non-deterministic behavior (time, random, system state)
- [ ] Deep inheritance hierarchies
- [ ] Tight coupling to framework internals

### Recommendations Summary
| Priority | Action | Effort | Test Coverage Unlocked |
|----------|--------|--------|------------------------|
| 1 | [most impactful change] | [Low/Medium/High] | [what becomes testable] |
| 2 | ... | ... | ... |

### Test Strategy After Fixes
- **Unit tests**: [what becomes unit-testable after fixes]
- **Integration tests**: [what integration points are now mockable]
- **E2E tests**: [any remaining areas that still need e2e coverage]
```
