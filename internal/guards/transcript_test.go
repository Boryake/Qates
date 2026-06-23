package guards

import (
	"strings"
	"testing"
)

// The transcript parser is the entire correctness spine of the
// qa-delegation guard — if it says "delegated" when it wasn't, the
// gate does nothing; if it says "not delegated" when it was, real
// work gets blocked. These tests pin the boundary conditions that
// matter in practice.

func TestIsRealUserTurn(t *testing.T) {
	tests := []struct {
		name string
		ev   map[string]any
		want bool
	}{
		{
			name: "plain-text user message",
			ev: map[string]any{
				"type": "user",
				"message": map[string]any{
					"role":    "user",
					"content": "corré los tests de EAAAAC-235",
				},
			},
			want: true,
		},
		{
			name: "blocks with text content",
			ev: map[string]any{
				"type": "user",
				"message": map[string]any{
					"role": "user",
					"content": []any{
						map[string]any{"type": "text", "text": "generá los tests"},
					},
				},
			},
			want: true,
		},
		{
			name: "tool_result echoed as role=user",
			ev: map[string]any{
				"type": "user",
				"message": map[string]any{
					"role": "user",
					"content": []any{
						map[string]any{"type": "tool_result", "content": "ok"},
					},
				},
			},
			want: false,
		},
		{
			name: "assistant event",
			ev: map[string]any{
				"type":    "assistant",
				"message": map[string]any{"role": "assistant", "content": "hello"},
			},
			want: false,
		},
		{
			name: "whitespace-only string content",
			ev: map[string]any{
				"type":    "user",
				"message": map[string]any{"role": "user", "content": "   \n  "},
			},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRealUserTurn(tc.ev); got != tc.want {
				t.Fatalf("isRealUserTurn = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsQAAgentDelegation(t *testing.T) {
	tests := []struct {
		name string
		ev   map[string]any
		want bool
	}{
		{
			name: "Task tool with qa-automator",
			ev: map[string]any{
				"type": "assistant",
				"message": map[string]any{
					"role": "assistant",
					"content": []any{
						map[string]any{
							"type":  "tool_use",
							"name":  "Task",
							"input": map[string]any{"subagent_type": "qa-automator"},
						},
					},
				},
			},
			want: true,
		},
		{
			name: "legacy Agent tool name",
			ev: map[string]any{
				"type": "assistant",
				"message": map[string]any{
					"role": "assistant",
					"content": []any{
						map[string]any{
							"type":  "tool_use",
							"name":  "Agent",
							"input": map[string]any{"subagent_type": "qa-analyst"},
						},
					},
				},
			},
			want: true,
		},
		{
			name: "Task with a non-qa subagent",
			ev: map[string]any{
				"type": "assistant",
				"message": map[string]any{
					"role": "assistant",
					"content": []any{
						map[string]any{
							"type":  "tool_use",
							"name":  "Task",
							"input": map[string]any{"subagent_type": "general-purpose"},
						},
					},
				},
			},
			want: false,
		},
		{
			name: "other tool use in assistant message",
			ev: map[string]any{
				"type": "assistant",
				"message": map[string]any{
					"role": "assistant",
					"content": []any{
						map[string]any{"type": "tool_use", "name": "Bash", "input": map[string]any{}},
					},
				},
			},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isQAAgentDelegation(tc.ev); got != tc.want {
				t.Fatalf("isQAAgentDelegation = %v, want %v", got, tc.want)
			}
		})
	}
}

// scanTranscript is the end-to-end check. The cases below encode the
// three shapes we care about in real Claude Code sessions.

func TestScanTranscript_EmptyTranscript(t *testing.T) {
	got, err := scanTranscript(strings.NewReader(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got {
		t.Fatalf("empty transcript should yield no delegation, got true")
	}
}

func TestScanTranscript_DelegationInCurrentTurn(t *testing.T) {
	// Simulates: user asks → assistant delegates to qa-automator →
	// hook fires on a subsequent Write. We expect true.
	transcript := lines(
		userLine("write tests for EAAAAC-235"),
		assistantTaskLine("qa-automator"),
	)
	got, err := scanTranscript(strings.NewReader(transcript))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Fatalf("expected delegation=true, got false")
	}
}

func TestScanTranscript_DelegationOnlyInPreviousTurn(t *testing.T) {
	// Simulates: previous turn delegated, current turn is new user
	// request that the agent is handling inline. The delegation in
	// the old turn must NOT count — otherwise a single qa-automator
	// call at the start of the session would silence the gate forever.
	transcript := lines(
		userLine("analyze this ticket"),
		assistantTaskLine("qa-analyst"),
		userLine("now fix the test manually"),
	)
	got, err := scanTranscript(strings.NewReader(transcript))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got {
		t.Fatalf("delegation from previous turn should not count; got true")
	}
}

func TestScanTranscript_ToolResultEchoesDoNotResetTurn(t *testing.T) {
	// Simulates: user asks, assistant delegates, tool_result comes
	// back as a role=user event. The tool_result must not be treated
	// as a new user turn — doing so would reset the delegation flag
	// right after it was set.
	transcript := lines(
		userLine("write tests"),
		assistantTaskLine("qa-automator"),
		toolResultLine("generated 3 files"),
	)
	got, err := scanTranscript(strings.NewReader(transcript))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Fatalf("tool_result must not reset the turn; expected true, got false")
	}
}

// TestDetectInlineTestCode pins the heuristic that catches the failure
// mode discovered 2026-04-27: an agent writes Playwright/Cypress/Jest/
// pytest code as a markdown fenced block in chat without ever calling
// Write, Edit, or Task — bypassing the PreToolUse guard entirely.
//
// The detector returns InlineTestCode entries when a fenced block looks
// "test-shaped enough". Each table case spells out the exact threshold
// that decides yes/no, because the failure mode of a too-loose detector
// (false positives on every code-talking response) is just as bad as
// missing real violations.
func TestDetectInlineTestCode(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		wantCount int
		wantFw    string // expected framework on first match, empty if no match
	}{
		{
			name: "playwright spec inline",
			text: "Sure, here is the spec:\n\n" +
				"```ts\n" +
				"import { test, expect } from '@playwright/test';\n" +
				"\n" +
				"test('login happy path', async ({ page }) => {\n" +
				"  await page.goto('/login');\n" +
				"  await page.fill('#email', 'a@b.com');\n" +
				"  await page.click('button[type=submit]');\n" +
				"  await expect(page).toHaveURL(/dashboard/);\n" +
				"});\n" +
				"```\n",
			wantCount: 1,
			wantFw:    "playwright",
		},
		{
			name: "cypress spec inline",
			text: "```js\n" +
				"describe('login', () => {\n" +
				"  it('logs in', () => {\n" +
				"    cy.visit('/login');\n" +
				"    cy.get('#email').type('a@b.com');\n" +
				"    cy.get('button').click();\n" +
				"  });\n" +
				"});\n" +
				"```",
			wantCount: 1,
			wantFw:    "cypress",
		},
		{
			name: "pytest spec inline",
			text: "```python\n" +
				"import pytest\n" +
				"\n" +
				"def test_login_happy_path(client):\n" +
				"    response = client.post('/login', json={'email': 'a@b.com'})\n" +
				"    assert response.status_code == 200\n" +
				"    assert 'token' in response.json()\n" +
				"```",
			wantCount: 1,
			wantFw:    "pytest",
		},
		{
			name: "go test inline",
			text: "```go\n" +
				"func TestLoginHappyPath(t *testing.T) {\n" +
				"    got := Login(\"a@b.com\", \"pass\")\n" +
				"    if got.Status != 200 {\n" +
				"        t.Errorf(\"expected 200, got %d\", got.Status)\n" +
				"    }\n" +
				"}\n" +
				"```",
			wantCount: 1,
			wantFw:    "go",
		},
		{
			name: "two specs in one message",
			text: "First the login:\n" +
				"```ts\n" +
				"test('login', async ({ page }) => { await page.goto('/'); await expect(page).toHaveTitle(/Home/); });\n" +
				"```\n" +
				"And the logout:\n" +
				"```ts\n" +
				"test('logout', async ({ page }) => { await page.click('#logout'); await expect(page.url()).toContain('/login'); });\n" +
				"```",
			wantCount: 2,
			wantFw:    "playwright",
		},
		{
			name:      "no fenced blocks at all",
			text:      "I would call qa-automator and ask it to write the spec for you.",
			wantCount: 0,
		},
		{
			name: "fenced block but not test-shaped",
			text: "Here's the function:\n" +
				"```ts\n" +
				"function add(a: number, b: number): number {\n" +
				"  return a + b;\n" +
				"}\n" +
				"```",
			wantCount: 0,
		},
		{
			name: "tiny snippet showing what a test looks like — too short to count",
			text: "A Playwright test usually starts like this:\n" +
				"```ts\n" +
				"test('name', async () => { /* ... */ });\n" +
				"```\n" +
				"That's the canonical shape.",
			wantCount: 0,
		},
		{
			name: "ambiguous code mentioning expect but not a test body",
			text: "```ts\n" +
				"// pseudo: expect the API to return\n" +
				"const result = await api.call();\n" +
				"```",
			wantCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := detectInlineTestCode(tt.text)
			if len(got) != tt.wantCount {
				t.Fatalf("detectInlineTestCode returned %d matches, want %d. matches=%+v",
					len(got), tt.wantCount, got)
			}
			if tt.wantCount > 0 && got[0].Framework != tt.wantFw {
				t.Errorf("first match framework = %q, want %q", got[0].Framework, tt.wantFw)
			}
		})
	}
}

// TestAuditTranscript_DetectsInlineTestCodeWithoutDelegation is the
// regression test for the screenshot-evidence bug: an agent receives a
// QA request, writes a Playwright spec inline as a fenced block, never
// calls Task or Write, and ends the turn. The PreToolUse guard saw
// nothing (no Write to a test path) and the previous Stop audit also
// saw nothing (TestFileWrites was empty, audit considered the turn
// "clean"). After the fix the audit must surface the inline code so
// the violation log captures it.
func TestAuditTranscript_DetectsInlineTestCodeWithoutDelegation(t *testing.T) {
	transcript := strings.Join([]string{
		// User asks for a Playwright spec.
		`{"type":"user","message":{"role":"user","content":"Generá un test e2e con Playwright para el login"}}`,
		// Assistant responds with code inline, NO tool_use.
		`{"type":"assistant","message":{"role":"assistant","content":[` +
			`{"type":"text","text":"Acá tenés el spec:\n\n` +
			"```ts\\nimport { test, expect } from '@playwright/test';\\n\\n" +
			"test('login', async ({ page }) => {\\n" +
			"  await page.goto('/login');\\n" +
			"  await page.fill('#email', 'a@b.com');\\n" +
			"  await page.click('button');\\n" +
			"  await expect(page).toHaveURL(/dashboard/);\\n" +
			"});\\n```\"}" +
			`]}}`,
	}, "\n")

	audit, err := auditTranscript(strings.NewReader(transcript))
	if err != nil {
		t.Fatalf("auditTranscript: %v", err)
	}

	if audit.Delegated {
		t.Error("audit.Delegated = true, want false (no Task/Agent tool_use in this turn)")
	}
	if len(audit.TestFileWrites) != 0 {
		t.Errorf("audit.TestFileWrites = %v, want empty (no Write/Edit happened)",
			audit.TestFileWrites)
	}
	if len(audit.InlineTestCode) == 0 {
		t.Fatal("audit.InlineTestCode is empty, want at least one entry — agent wrote a Playwright spec inline")
	}
	if got := audit.InlineTestCode[0].Framework; got != "playwright" {
		t.Errorf("first inline match framework = %q, want %q", got, "playwright")
	}
}

// TestAuditTranscript_InlineTestCodeAfterDelegationIsAllowed pins the
// inverse: if the assistant DID call Task/Agent for a qa-* sub-agent
// and only THEN wrote a code excerpt (e.g. summarizing what the
// sub-agent produced), this is compliant. The audit reports
// Delegated=true and Stop guard suppresses the inline log.
func TestAuditTranscript_InlineTestCodeAfterDelegationIsAllowed(t *testing.T) {
	transcript := strings.Join([]string{
		`{"type":"user","message":{"role":"user","content":"Generá un test"}}`,
		// Proper delegation.
		`{"type":"assistant","message":{"role":"assistant","content":[` +
			`{"type":"tool_use","name":"Task","input":{"subagent_type":"qa-automator","prompt":"..."}}` +
			`]}}`,
		// Later in the turn the assistant cites a code excerpt — fine.
		`{"type":"assistant","message":{"role":"assistant","content":[` +
			`{"type":"text","text":"qa-automator produjo:\n\n` +
			"```ts\\ntest('login', async ({ page }) => { await page.goto('/'); await expect(page).toHaveTitle('Home'); });\\n```\"}" +
			`]}}`,
	}, "\n")

	audit, err := auditTranscript(strings.NewReader(transcript))
	if err != nil {
		t.Fatalf("auditTranscript: %v", err)
	}

	if !audit.Delegated {
		t.Error("audit.Delegated = false, want true (Task call to qa-automator present)")
	}
	// InlineTestCode may or may not contain entries — what matters is
	// the Delegated flag. The Stop guard's logic uses Delegated as the
	// gate before logging anything.
}

func TestScanTranscript_MalformedLineIsSkipped(t *testing.T) {
	// Claude Code occasionally writes partial lines while a session
	// is active. The guard must not crash — skip and keep going.
	transcript := userLine("write tests") + "\n{this is not json}\n" + assistantTaskLine("qa-automator")
	got, err := scanTranscript(strings.NewReader(transcript))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Fatalf("malformed line should not prevent detection of valid delegation")
	}
}

// --- helpers ---------------------------------------------------------

func lines(ls ...string) string {
	return strings.Join(ls, "\n") + "\n"
}

func userLine(text string) string {
	return `{"type":"user","message":{"role":"user","content":"` + text + `"}}`
}

func assistantTaskLine(subagent string) string {
	return `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","name":"Task","input":{"subagent_type":"` + subagent + `"}}]}}`
}

func toolResultLine(text string) string {
	return `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","content":"` + text + `"}]}}`
}
