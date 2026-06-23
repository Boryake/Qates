# QATES — QA Agentic Testing Ecosystem

## What is this

A Go CLI that configures AI coding agents (Claude Code, Cursor, Windsurf, Gemini) with specialized QA capabilities. It injects QA agent prompts, skills, and workflow orchestrations into the agent's configuration.

## Architecture

- **AI Agent Adapters** (`internal/agents/`): Interface for AI coding agents. Each adapter knows where to put config files.
- **QA Agents** (`internal/qaagents/`): 5 specialized QA sub-agents + 1 orchestrator. Each has a focused system prompt and skill set.
- **Skills** (`skills/`): Atomic QA capabilities (markdown + YAML frontmatter). Scoped to specific QA agents.
- **Workflows** (`workflows/`): Compound orchestrations that delegate to QA agents in sequence/parallel.
- **Presets**: Foundation (mes 1-2), Acceleration (mes 3-4), Optimization (mes 5-6) — mapped to transformation roadmap.

## QA Agents

| Agent | Responsibility |
|-------|---------------|
| `qa-analyst` | Requirements analysis, test plans, risk matrices, Jira/ADO ticket reading, Confluence publishing |
| `qa-test-designer` | Test case design (functional, edge, negative, exploratory, contract, test data), Jira/ADO test linking |
| `qa-automator` | Automation scripts (unit, integration, e2e, performance, security, a11y, visual regression) |
| `qa-reviewer` | PR review, testability, coverage, regression selection |
| `qa-ops` | Bug triage, smoke tests, release reports, test maintenance, Jira/ADO bug reporting |

## Commands

```bash
qates install --agent claude-code --preset foundation
qates detect [project-path]
qates sync
```

## Development

```bash
go build ./...
go test ./...
go run ./cmd/qates install --agent claude-code --preset foundation
```

## Conventions

- Skills use YAML frontmatter with `name`, `description`, `license`, `metadata` (author, version, agent, phase)
- Workflows define execution plans with parallel/sequential phases
- Embedded assets live in `internal/assets/` (mirrored from top-level `skills/` and `workflows/`)
- AI agent adapters implement the `agents.Adapter` interface
- QA agents are registered in `internal/qaagents/registry.go`
- Presets are defined in `internal/components/skills/presets.go`
