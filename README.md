# QATES — QA Agentic Testing Ecosystem

One command. Any agent. QA agentic configured and ready.

QATES transforms manual QA teams into agentic testing powerhouses by injecting **specialized QA agents**, **skills**, and **workflow orchestrations** into AI coding agents.

## How it works

```
qates install --agent claude-code --preset foundation
```

This single command:

1. **Injects 51 QA skills** — atomic capabilities like test generation, API testing, security checks, performance tests, output validation, cross-session memory
2. **Configures 5 QA sub-agents** — specialized agents that Claude launches internally via the Agent tool
3. **Enables 4 workflows** — orchestrated pipelines that coordinate multiple agents in sequence/parallel

After installing, open a new conversation in your AI coding agent and ask for QA work. The agent reads the injected skills and knows how to delegate to specialized QA sub-agents.

## Install

```bash
# Homebrew (macOS) — requires the FacundoPasqua/homebrew-tap repo to exist
brew tap FacundoPasqua/tap
brew install qates

# Go toolchain (any platform, Go 1.26+)
go install github.com/FacundoPasqua/qates/cmd/qates@latest
```

Or download a pre-built binary for your platform from [GitHub Releases](https://github.com/FacundoPasqua/Qates/releases) — archives ship for macOS (amd64/arm64), Linux (amd64/arm64), and Windows (amd64), with a `checksums.txt` for verification.

### Claude Code plugin (no binary required)

This repository doubles as a [Claude Code plugin marketplace](https://code.claude.com/docs/en/plugin-marketplaces). Inside Claude Code:

```shell
/plugin marketplace add FacundoPasqua/Qates
/plugin install qates@qates
```

This installs the 5 QA sub-agents, all skills, and a `qa-orchestrator` skill that routes QA requests to them. The committed plugin lives in `claude-plugin/qates/` and is regenerated from the embedded assets with `qates export plugin` (CI fails if it drifts). The plugin channel does not include the enforcement hooks or `qates verify` integration — those need the qates binary.

## Quick Start

```bash
# Clone and build (Go 1.26+)
git clone https://github.com/FacundoPasqua/Qates.git
cd Qates
go build -o qates ./cmd/qates

# Install into Claude Code with the Foundation preset
./qates install --agent claude-code --preset foundation

# Or use the interactive TUI
./qates install

# Detect available agents and test frameworks
./qates detect .

# Check project readiness (stack, tools, QATES state, score)
./qates doctor

# Summarize observable adoption signals (no ROI guesswork)
./qates report adoption

# Validate generated tests compile/lint (mitigates test hallucinations)
./qates verify --level medium

# Install a pre-commit hook that runs verify on staged files
./qates hook install --flavour auto --level medium

# Uninstall
./qates uninstall --agent claude-code
```

## Supported AI Agents

Not every AI coding agent exposes the same primitives. QATES installs the highest-fidelity configuration each one supports — below is the honest maturity matrix.

| Agent | Tier | Skills | Workflows | MCP | Sub-agent delegation | Maturity |
|-------|------|:------:|:---------:|:---:|----------------------|----------|
| **Claude Code** | Tier 1 | ✓ | ✓ | ✓ | **Real** — native `Agent` tool spawns the 5 QA sub-agents in isolated contexts | Production |
| **Cursor** | Tier 1 | ✓ | ✓ | ✓ | **Simulated** — QA agent prompts live in `~/.cursor/rules/qates.mdc`; Cursor follows them inline rather than spawning child agents | Beta |
| **Windsurf** | Tier 2 | ✓ | ✓ | ✓ | **Simulated** — same model as Cursor (instructions file, no separate agent context) | Beta |
| **Gemini CLI** | Tier 2 | ✓ | ✗ | ✓ | **Skills-only** — no workflow step engine; agents are invoked as inline skills | Experimental |

- **Real delegation** means each QA sub-agent gets its own context window and tool budget (Claude's `Agent` tool).
- **Simulated delegation** means the orchestrator follows role prompts serially in a single context — still specialized, but no isolation between roles.
- **Skills-only** means framework scaffolds and test-generation skills install normally, but the multi-agent workflow orchestrations do not.

If marketing materials promise "specialized sub-agents", that claim holds literally only for Claude Code today. The rest are first-class from a *skills* standpoint; the delegation gap is a platform limitation, not a QATES bug.

## QA Agents

QATES configures 5 specialized QA sub-agents that the AI coding agent delegates to:

| Agent | Responsibility |
|-------|---------------|
| `qa-analyst` | Requirements analysis, test plans, risk matrices, Jira/ADO ticket reading |
| `qa-test-designer` | Test case design (functional, edge, negative, exploratory, contract) |
| `qa-automator` | Automation scripts (unit, integration, e2e, performance, security, a11y) |
| `qa-reviewer` | PR review, testability, coverage analysis, regression selection |
| `qa-ops` | Bug triage, smoke tests, release reports, Jira/ADO bug reporting |

## Skills (51)

Organized by SDLC phase:

| Phase | Skills |
|-------|--------|
| **Planning** (3) | prd-analyzer, test-plan-gen, risk-matrix-gen |
| **Development** (4) | unit-test-gen, integration-test-gen, testability-review, output-validator |
| **Testing** (7) | e2e-test-gen, api-test-gen, regression-selector, exploratory-guide, coverage-analyzer, mobile-test-gen, data-driven-test-gen |
| **Release** (4) | smoke-test-gen, bug-triage, test-maintenance, release-report-gen |
| **Frameworks** (6) | playwright-scaffold, playwright-mcp-runtime, cypress-scaffold, appium-scaffold, detox-scaffold, postman-scaffold |
| **Advanced** (6) | performance-test-gen, security-test-gen, accessibility-test-gen, visual-regression-gen, contract-test-gen, test-data-gen |
| **Integrations** (8) | jira-ticket-reader, jira-bug-reporter, jira-testcase-linker, jira-thin-batch-update, ado-workitem-reader, ado-bug-reporter, ado-testcase-linker, confluence-publisher |
| **Formats & Protocols** (6) | testcase-format-default, testcase-format-xray, bug-format-default, bug-format-incident-style, bug-thin, format-mirror |
| **Memory** (7) | project-context-loader, project-context-saver, bug-pattern-memory, flaky-test-memory, coverage-gap-tracker, validation-memory, memory-fallback-protocol |

The catalog intentionally separates **Formats & Protocols** from execution skills: those entries do not generate tests by themselves; they keep Jira/Xray/incident outputs compact and aligned with the project format. This is why the visible catalog sums to 51 instead of the older 43-skill baseline.

### Memory: 3-Layer Design

QATES ships memory as a first-class capability with graceful degradation:

| Layer | Backend | When active |
|-------|---------|-------------|
| **1. engram MCP** | [engram](https://github.com/Gentleman-Programming/engram) — semantic search, auto-compaction, cross-session | Preferred. Used whenever the `mem_*` tools are available in the agent. |
| **2. File store** | Plain markdown under `~/.qates/memory/` | Fallback. Works on any machine, no MCP required. Materialized at install time by `qates install`. |
| **3. Install gate** | `qates install` enforces the rule | `--preset acceleration` and `--preset optimization` abort if neither Layer 1 nor Layer 2 is reachable. `--preset foundation` warns but proceeds so evaluators can try QATES without any MCP setup. Use `--skip-memory-gate` as an escape hatch for CI / air-gapped runs. |

The `memory-fallback-protocol` skill documents the file layout, YAML frontmatter, and topic-key schema the other six memory skills reference when engram is absent — so an engram-less install is still fully functional, just without semantic search.

## Workflows

| Workflow | What it does | Agents used |
|----------|-------------|-------------|
| `spec-to-test` | Requirements → test cases → automation scripts | analyst → designer → automator |
| `pr-guardian` | Automated QA on every PR | reviewer ∥ automator → reviewer |
| `regression-shield` | Smart regression before releases | reviewer → automator ∥ ops → ops |
| `bug-hunter` | Proactive bug detection | ops → analyst ∥ automator |

## Presets

Mapped to a 6-month QA transformation roadmap:

| Preset | When | Skills | Agents | Workflows |
|--------|------|--------|--------|-----------|
| `foundation` | Month 1-2 | 9 | 2 | 1 |
| `acceleration` | Month 3-4 | 39 | 4 | 3 |
| `optimization` | Month 5-6 | 51 | 5 | 4 |

## Framework Detection

QATES auto-detects test frameworks in your project:

Playwright, Cypress, Jest, Vitest, pytest, Go test, Appium, Detox, Postman/Newman

## Integrations

With the right MCP servers configured, QATES can:

- **Read** tickets from Jira and Azure DevOps
- **Create** bugs in Jira and Azure DevOps
- **Link** test cases to tickets
- **Publish** test plans and release reports to Confluence

## Commands

| Command | What it does |
|---------|-------------|
| `qates install` | Install QA agents, skills, workflows into the target AI agent |
| `qates uninstall` | Remove QATES config from the target AI agent |
| `qates detect` | Detect AI agents, languages, and test frameworks in a project |
| `qates doctor` | Full readiness diagnostic: stack + tools + QATES state + MCP + 0-10 score |
| `qates report adoption` | Summarize observable adoption signals: install state, readiness, MCP coverage, enforcement, violations and recommendations |
| `qates verify` | Validate generated tests across JS/TS, Go, Python and Playwright (syntax, lint/tooling, framework discovery) — `--level light\|medium\|full` |
| `qates hook install` | Generate a git pre-commit hook that runs `qates verify` on staged files |
| `qates hook uninstall` | Remove the QATES-managed hook (leaves user-authored hooks untouched) |
| `qates sync` | Re-inject skills, workflows, and orchestrator prompt after a QATES update (idempotent with `install`) |
| `qates export plugin` | Export the embedded QA agents and skills as a Claude Code plugin directory (`--out`, `--plugin-version`) |
| `qates setup memory` | Enable engram-backed cross-session memory for QA agents |
| `qates track status` | Show whether opt-in usage tracking is enabled and exactly what is (and is not) collected |

## Usage metrics (opt-in)

QATES can measure its own adoption — locally, and only if you ask it to:

```bash
qates install --agent claude-code --preset acceleration --usage-tracking
qates report adoption --html report.html
```

With `--usage-tracking`, QATES registers PreToolUse/PostToolUse hooks (`qates track …`)
that append privacy-safe events to `~/.qates/usage.jsonl`:

- **Collected**: qa-* sub-agent delegations (agent name, start/end timestamps),
  test-file artifacts (file *extension* only, e.g. `.spec.ts`), test runs
  (runner *name* only, e.g. `playwright`), session id, and a project slug
  (directory basename).
- **Never collected**: file paths, file contents, command strings, prompts, or
  any conversation content. Nothing leaves your machine.

`qates report adoption --html <path>` renders a self-contained HTML report
(inline CSS + SVG, no JavaScript, no external resources) with measured metrics:
artifacts generated, per-agent task counts and mean durations, weekly artifact
trend, and the delegation rate. All numbers are measured from recorded events —
QATES deliberately reports no estimated "time saved". Disable tracking by
re-running `qates install` without the flag; `qates uninstall` removes the
hooks and preserves the event log.

## Development

```bash
go build ./...
go test ./...
go run ./cmd/qates install --agent claude-code --preset foundation
```

### Releasing

Releases are tag-driven. Tag the commit and push — CI re-runs the quality gates, then GoReleaser builds the archives, publishes the GitHub Release, and updates the Homebrew tap:

```bash
git tag v0.3.0
git push origin v0.3.0
```

To smoke-test the release config locally: `make release-check` (validate) or `make release-snapshot` (full local build into `dist/`, nothing published).

## Architecture

```
┌─────────────────────────────────┐
│     QA Orchestrator             │  ← Coordinates, delegates
└──────────┬──────────────────────┘
           │
    ┌──────┼──────────┬──────────────┬───────────────┐
    ▼      ▼          ▼              ▼               ▼
 Analyst  Designer   Automator    Reviewer      Ops
 Agent    Agent      Agent        Agent         Agent
```

Each QA agent runs as an independent sub-agent with its own context window, launched via the AI coding agent's native Agent tool.

## License

MIT
