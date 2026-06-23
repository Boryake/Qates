package assets

import "embed"

// QAAgentPrompts embeds the QA agent system prompt files.
//
//go:embed all:qaagents
var QAAgentPrompts embed.FS

// Skills embeds all skill files mirrored under internal/assets/skills/.
//
//go:embed all:skills
var Skills embed.FS

// Workflows embeds all workflow files.
//
//go:embed all:workflows
var Workflows embed.FS
