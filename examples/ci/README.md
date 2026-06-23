# QATES — CI Templates

Ready-to-copy CI configurations that invoke `qates verify` against generated
test output before a PR gets human review.

## Why

The QA Transformation Plan (§7 Riesgos y Mitigaciones) lists **hallucinations
in test generation** as a medium-probability, medium-impact risk. Running
`qates verify` in CI is the automated second line of defense — the first being
the `output-validator` skill that fires inline with the generating agent.

## Available templates

| Platform | File | Notes |
|----------|------|-------|
| GitHub Actions | [`github-actions/qa-verify.yml`](./github-actions/qa-verify.yml) | Triggers on PRs that touch test directories. Uploads JSON report as artifact. |

## Levels

`qates verify --level` accepts:

- `light` — syntax check only (`node --check`). Fast, catches parse errors.
- `medium` *(default)* — syntax + `tsc --noEmit` + `eslint`. Recommended for CI.
- `full` — medium + `playwright test --list` discovery check. Use only if the
  target project installs `@playwright/test`.

## Local dry-run

```bash
qates verify --level medium tests/ e2e/
qates verify --level medium --json tests/login.spec.ts > report.json
```

Exit code is non-zero when any validator reports `StatusFail`. Tool-missing
statuses (eslint not installed, etc.) are informational and do NOT fail the
build.
