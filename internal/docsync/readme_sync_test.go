// Package docsync holds cross-cutting tests that validate documentation
// stays in sync with the code. This package deliberately has no runtime
// code — its only purpose is to fail CI when the README drifts from the
// model.
//
// Why a dedicated package: the README is not an asset (not embedded) and
// does not belong to the model package (model doesn't know about the
// README). Keeping the sync test here makes "what keeps the docs honest?"
// a single file to read and reason about.
//
// Named "docsync" (not "docs") because a local git exclude ignores any
// "docs/" directory — the rename sidesteps that without touching the
// user's exclude file.
package docsync

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/FacundoPasqua/qates/internal/components/skills"
	"github.com/FacundoPasqua/qates/internal/model"
)

// readmePath resolves the repo-root README.md relative to THIS test file.
// We deliberately avoid `os.Getwd()` — `go test` runs with the test's
// package as CWD, but that's implementation detail. Anchoring to the test
// file via runtime.Caller is robust across `go test ./...` and IDE runs.
func readmePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("runtime.Caller failed")
	}
	// file = .../internal/docs/readme_sync_test.go → repo root is two up.
	return filepath.Join(filepath.Dir(file), "..", "..", "README.md")
}

func readREADME(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(readmePath(t))
	if err != nil {
		t.Fatalf("cannot read README.md: %v", err)
	}
	return string(data)
}

// TestREADMESkillCountMatchesModel catches the most common drift: someone
// adds a skill to model.AllSkills() and forgets to bump the three places
// in the README. The previous sprint hit exactly this (43 → 49 lag).
//
// What we check:
//   - The "Injects N QA skills" marketing line matches len(AllSkills()).
//   - The "## Skills (N)" section header matches len(AllSkills()).
//   - The Optimization preset row matches len(AllSkills()) (it's the
//     catalog total — Optimization returns all skills).
func TestREADMESkillCountMatchesModel(t *testing.T) {
	total := len(model.AllSkills())
	readme := readREADME(t)

	cases := []struct {
		name    string
		pattern *regexp.Regexp
		want    int
	}{
		{
			name:    "marketing line (Injects N QA skills)",
			pattern: regexp.MustCompile(`Injects (\d+) QA skills`),
			want:    total,
		},
		{
			name:    "Skills section header (## Skills (N))",
			pattern: regexp.MustCompile(`## Skills \((\d+)\)`),
			want:    total,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertReadmeCount(t, readme, tc.pattern, tc.want)
		})
	}
}

// TestREADMEPresetCountsMatchModel guards the preset table. The table
// claims fixed counts per preset; those must equal what skills.ForPreset
// actually returns at runtime. Any mismatch means the README is lying
// about what a user gets when they run `qates install --preset X`.
func TestREADMEPresetCountsMatchModel(t *testing.T) {
	readme := readREADME(t)

	// Table row format in the README:
	// | `<preset>` | Month X-Y | <skills> | <agents> | <workflows> |
	rowPattern := func(preset string) *regexp.Regexp {
		return regexp.MustCompile(
			"\\|\\s*`" + preset + "`\\s*\\|[^|]+\\|\\s*(\\d+)\\s*\\|",
		)
	}

	cases := []struct {
		name   string
		preset model.PresetID
	}{
		{"foundation", model.PresetFoundation},
		{"acceleration", model.PresetAcceleration},
		{"optimization", model.PresetOptimization},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := len(skills.ForPreset(tc.preset))
			assertReadmeCount(t, readme, rowPattern(tc.name), want)
		})
	}
}

// TestREADMEDoesNotContainLegacySkillCounts catches stale copy that survived
// past count updates. Exact regex count checks above protect the main matrix;
// this protects prose from keeping old "43 skills" promises alive.
func TestREADMEDoesNotContainLegacySkillCounts(t *testing.T) {
	readme := readREADME(t)
	for _, stale := range []string{
		"43 skills",
		"skills (43)",
		"43 QA skills",
		"| `acceleration` | Month 3-4 | 30 |",
		"| `optimization` | Month 5-6 | 43 |",
	} {
		if strings.Contains(readme, stale) {
			t.Fatalf("README.md contains stale QATES capability count %q", stale)
		}
	}
}

func TestREADMESkillTableSumsToModelCount(t *testing.T) {
	readme := readREADME(t)
	section := readmeSkillsSection(t, readme)
	row := regexp.MustCompile(`\| \*\*[^*]+\*\* \((\d+)\) \|`)

	matches := row.FindAllStringSubmatch(section, -1)
	if len(matches) == 0 {
		t.Fatal("README.md Skills table has no count rows")
	}

	total := 0
	for _, match := range matches {
		count, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("invalid skill table count %q: %v", match[1], err)
		}
		total += count
	}

	want := len(model.AllSkills())
	if total != want {
		t.Fatalf("README Skills table sums to %d, want %d. Update category rows so visible math matches model.AllSkills().", total, want)
	}
}

func TestREADMEShowsPost43SkillDelta(t *testing.T) {
	section := readmeSkillsSection(t, readREADME(t))
	for _, required := range []string{
		"playwright-mcp-runtime",
		"jira-thin-batch-update",
		"testcase-format-default",
		"testcase-format-xray",
		"bug-format-default",
		"bug-format-incident-style",
		"bug-thin",
		"format-mirror",
		"Formats & Protocols",
	} {
		if !strings.Contains(section, required) {
			t.Fatalf("README Skills table does not expose post-43 skill/protocol %q", required)
		}
	}
}

func readmeSkillsSection(t *testing.T, readme string) string {
	t.Helper()
	start := strings.Index(readme, "## Skills (")
	if start == -1 {
		t.Fatal("README.md missing Skills section")
	}
	rest := readme[start:]
	next := strings.Index(rest[len("## Skills ("):], "\n## ")
	if next == -1 {
		return rest
	}
	return rest[:len("## Skills (")+next]
}

// assertReadmeCount extracts the first capture group from pattern, parses
// it as an int, and compares to want. On mismatch it prints a message
// that tells the reader EXACTLY which line to fix and what to change it
// to — no hunting required.
func assertReadmeCount(t *testing.T, readme string, pattern *regexp.Regexp, want int) {
	t.Helper()
	match := pattern.FindStringSubmatch(readme)
	if match == nil {
		t.Fatalf("README.md does not contain expected pattern %q — did the section get renamed?",
			pattern.String())
	}
	got, err := strconv.Atoi(match[1])
	if err != nil {
		t.Fatalf("pattern matched %q but group is not an int: %v", match[0], err)
	}
	if got != want {
		t.Errorf("README count drift: pattern %q matched %q (=%d) but model says %d.\n"+
			"Fix: update README.md to use %d.",
			pattern.String(), match[0], got, want, want)
	}
}
