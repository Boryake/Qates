package verify

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeRunner returns a scripted CommandOutput keyed by the first arg (binary
// name). Useful because our validators mostly care about the exit code and
// stderr content, not the full argv.
type fakeRunner struct {
	responses map[string]CommandOutput
	calls     []fakeCall
}

type fakeCall struct {
	Name string
	Args []string
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{responses: make(map[string]CommandOutput)}
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) CommandOutput {
	f.calls = append(f.calls, fakeCall{Name: name, Args: args})
	if resp, ok := f.responses[name]; ok {
		return resp
	}
	return CommandOutput{ExitCode: 0}
}

func (f *fakeRunner) setResponse(binary string, out CommandOutput) {
	f.responses[binary] = out
}

// --- node --check / jsValidator -----------------------------------------

func TestJSValidator_Applies(t *testing.T) {
	v := newJSValidator(newFakeRunner(), time.Second)
	if !v.Applies(File{Ext: ".js"}) {
		t.Error("should apply to .js")
	}
	if v.Applies(File{Ext: ".ts"}) {
		t.Error("should NOT apply to .ts")
	}
}

func TestParseNodeCheckOutput(t *testing.T) {
	stderr := `C:\project\foo.js:12
  foo(( => {
       ^^

SyntaxError: Unexpected token '=>'
    at wrapSafe (internal/modules/cjs/loader.js:915:16)
`
	issues := parseNodeCheckOutput(stderr, `C:\project\foo.js`)
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d: %+v", len(issues), issues)
	}
	if issues[0].Line != 12 {
		t.Errorf("line = %d, want 12", issues[0].Line)
	}
	if !strings.Contains(issues[0].Message, "SyntaxError") {
		t.Errorf("unexpected message: %q", issues[0].Message)
	}
}

// --- gofmt / go test validators -----------------------------------------

func TestGoFmtValidator_Applies(t *testing.T) {
	v := newGoFmtValidator(newFakeRunner(), time.Second)
	if !v.Applies(File{Ext: ".go"}) {
		t.Error("should apply to .go")
	}
	if v.Applies(File{Ext: ".ts"}) {
		t.Error("should NOT apply to .ts")
	}
}

func TestParseGoTestOutput(t *testing.T) {
	raw := `# example.com/app/internal/foo
internal/foo/foo_test.go:12:9: undefined: missingThing
internal/foo/foo.go:4:2: expected declaration, found '}'
FAIL	example.com/app/internal/foo [setup failed]`
	issues := parseGoTestOutput(raw, "internal/foo/foo_test.go")
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue for target file, got %d: %+v", len(issues), issues)
	}
	if issues[0].Line != 12 {
		t.Errorf("line = %d, want 12", issues[0].Line)
	}
	if !strings.Contains(issues[0].Message, "undefined") {
		t.Errorf("unexpected message: %q", issues[0].Message)
	}
}

func TestGoTestListValidator_AppliesOnlyToGoTests(t *testing.T) {
	v := newGoTestListValidator(newFakeRunner(), "", time.Second)
	if !v.Applies(File{Path: "pkg/foo_test.go", Ext: ".go"}) {
		t.Error("should apply to *_test.go")
	}
	if v.Applies(File{Path: "pkg/foo.go", Ext: ".go"}) {
		t.Error("should NOT apply to non-test .go files")
	}
}

func TestGoTestListValidator_PackageArgRelativeToProjectRoot(t *testing.T) {
	projectRoot := t.TempDir()
	testFile := projectRoot + "/internal/foo/foo_test.go"
	v := newGoTestListValidator(newFakeRunner(), projectRoot, time.Second)

	got := v.packageArg(testFile)
	want := "." + string(filepath.Separator) + filepath.Join("internal", "foo")
	if got != want {
		t.Errorf("packageArg = %q, want %q", got, want)
	}
}

// --- python validators --------------------------------------------------

func TestPythonCompileValidator_Applies(t *testing.T) {
	v := newPythonCompileValidator(newFakeRunner(), time.Second)
	if !v.Applies(File{Ext: ".py"}) {
		t.Error("should apply to .py")
	}
	if v.Applies(File{Ext: ".go"}) {
		t.Error("should NOT apply to .go")
	}
}

func TestParsePythonCompileOutput(t *testing.T) {
	raw := `  File "tests/test_login.py", line 7
    assert (
           ^
SyntaxError: '(' was never closed`
	issues := parsePythonCompileOutput(raw)
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d: %+v", len(issues), issues)
	}
	if issues[0].Line != 7 {
		t.Errorf("line = %d, want 7", issues[0].Line)
	}
	if !strings.Contains(issues[0].Message, "SyntaxError") {
		t.Errorf("unexpected message: %q", issues[0].Message)
	}
}

func TestPytestCollectValidator_AppliesOnlyToPytestFiles(t *testing.T) {
	v := newPytestCollectValidator(newFakeRunner(), "", time.Second)
	if !v.Applies(File{Path: "tests/test_login.py", Ext: ".py"}) {
		t.Error("should apply to pytest-style files")
	}
	if v.Applies(File{Path: "src/login.py", Ext: ".py"}) {
		t.Error("should NOT apply to non-test .py files")
	}
}

func TestRuffValidator_AppliesToPython(t *testing.T) {
	v := newRuffValidator(newFakeRunner(), "", time.Second)
	if !v.Applies(File{Ext: ".py"}) {
		t.Error("should apply to .py")
	}
	if v.Applies(File{Ext: ".ts"}) {
		t.Error("should NOT apply to .ts")
	}
}

func TestParseRuffJSON(t *testing.T) {
	raw := `[{
		"code":"F401",
		"message":"unused import",
		"location":{"row":3,"column":1}
	}]`
	issues, err := parseRuffJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 issue, got %d", len(issues))
	}
	if issues[0].Rule != "F401" || issues[0].Line != 3 || issues[0].Column != 1 {
		t.Errorf("unexpected issue: %+v", issues[0])
	}
}

func TestPostmanCollectionValidator_Applies(t *testing.T) {
	v := newPostmanCollectionValidator(newFakeRunner(), time.Second)
	if !v.Applies(File{Path: "api.postman_collection.json", Ext: ".json"}) {
		t.Error("should apply to Postman collection JSON")
	}
	if v.Applies(File{Path: "env.postman_environment.json", Ext: ".json"}) {
		t.Error("should NOT apply to Postman environment JSON")
	}
}

func TestValidatePostmanCollection(t *testing.T) {
	valid := `{"info":{"name":"API","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[]}`
	if issues := validatePostmanCollectionJSON([]byte(valid)); len(issues) != 0 {
		t.Fatalf("valid collection produced issues: %+v", issues)
	}

	invalid := `{"info":{"name":"API"},"item":"not-an-array"}`
	issues := validatePostmanCollectionJSON([]byte(invalid))
	if len(issues) == 0 {
		t.Fatal("expected structural issues for invalid collection")
	}
}

func TestNewmanValidator_AppliesToPostmanCollection(t *testing.T) {
	v := newNewmanValidator(newFakeRunner(), "", time.Second)
	if !v.Applies(File{Path: "api.postman_collection.json", Ext: ".json"}) {
		t.Error("should apply to Postman collection JSON")
	}
}

// --- tsc / tsValidator --------------------------------------------------

func TestTSValidator_Applies(t *testing.T) {
	v := newTSValidator(newFakeRunner(), "", time.Second, LevelMedium)
	if !v.Applies(File{Ext: ".ts"}) {
		t.Error("should apply to .ts")
	}
	if v.Applies(File{Ext: ".js"}) {
		t.Error("should NOT apply to .js")
	}
}

// TestTSValidator_MinLevelIsLight pins the contract that TypeScript files
// are validated even at `--level light`. Pre-Sprint 1 tsc was gated at
// LevelMedium, so `qates verify --level light` silently skipped every .ts
// file with "no validator matches extension .ts" — hiding real syntax
// errors behind an "all good" report.
func TestTSValidator_MinLevelIsLight(t *testing.T) {
	v := newTSValidator(newFakeRunner(), "", time.Second, LevelLight)
	if got := v.MinLevel(); got != LevelLight {
		t.Errorf("MinLevel() = %v, want LevelLight (P1-2 regression)", got)
	}
}

// TestTSValidator_LightMode_UsesSingleFileArgs pins the contract that at
// LevelLight the validator does NOT try to discover a tsconfig.json in
// the project tree. Light mode is meant to be zero-setup — a project-wide
// typecheck would surface cross-file errors that are out of scope for a
// fast syntax pass, defeating the whole purpose of `--level light`.
func TestTSValidator_LightMode_UsesSingleFileArgs(t *testing.T) {
	// Simulate a project that HAS a tsconfig.json at its root. At
	// LevelMedium+ the validator would pick it up; at LevelLight it
	// must ignore it and fall through to single-file args.
	projectRoot := t.TempDir()
	writeFile(t, projectRoot+"/tsconfig.json", `{"compilerOptions":{}}`)
	writeFile(t, projectRoot+"/a.ts", "const x: string = 1;")

	light := newTSValidator(newFakeRunner(), projectRoot, time.Second, LevelLight)
	args, projectMode := light.buildArgs(nil, projectRoot+"/a.ts")
	if projectMode {
		t.Error("light mode must NOT run in project mode (tsconfig.json discovered despite --level light)")
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--noEmit") || !strings.Contains(joined, "--skipLibCheck") {
		t.Errorf("light mode args missing expected single-file flags: %v", args)
	}

	// Sanity: at LevelMedium the exact same inputs SHOULD produce
	// project-mode invocation, so we know the regression guard is real.
	medium := newTSValidator(newFakeRunner(), projectRoot, time.Second, LevelMedium)
	_, projectMode = medium.buildArgs(nil, projectRoot+"/a.ts")
	if !projectMode {
		t.Error("medium mode should have picked up tsconfig.json (test setup drifted)")
	}
}

func TestParseTSCOutput(t *testing.T) {
	text := `tests/login.spec.ts:12:5 - error TS2345: Argument of type 'string' is not assignable to parameter of type 'number'.
tests/other.ts(7,3): error TS2322: Type 'string' is not assignable to type 'number'.
some noise line
`
	issues := parseTSCOutput(text)
	if len(issues) != 2 {
		t.Fatalf("expected 2 issues, got %d: %+v", len(issues), issues)
	}
	if issues[0].Line != 12 || issues[0].Column != 5 || issues[0].Rule != "TS2345" {
		t.Errorf("issue[0] wrong: %+v", issues[0])
	}
	if issues[1].Line != 7 || issues[1].Column != 3 || issues[1].Rule != "TS2322" {
		t.Errorf("issue[1] wrong: %+v", issues[1])
	}
}

// --- eslint / eslintValidator -------------------------------------------

func TestParseESLintJSON_Empty(t *testing.T) {
	issues, err := parseESLintJSON(`[]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Errorf("expected 0 issues, got %d", len(issues))
	}
}

func TestParseESLintJSON_WithMessages(t *testing.T) {
	raw := `[{
        "filePath": "/tmp/a.ts",
        "messages": [
            {"ruleId": "no-unused-vars", "severity": 2, "message": "x is unused", "line": 3, "column": 7},
            {"ruleId": "semi", "severity": 2, "message": "missing semicolon", "line": 10, "column": 15}
        ]
    }]`
	issues, err := parseESLintJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 2 {
		t.Fatalf("expected 2 issues, got %d", len(issues))
	}
	if issues[0].Rule != "no-unused-vars" || issues[0].Line != 3 {
		t.Errorf("issue[0] wrong: %+v", issues[0])
	}
	if issues[1].Rule != "semi" || issues[1].Line != 10 {
		t.Errorf("issue[1] wrong: %+v", issues[1])
	}
}

func TestParseESLintJSON_Malformed(t *testing.T) {
	_, err := parseESLintJSON(`not-json`)
	if err == nil {
		t.Error("expected error for malformed JSON")
	}
}

// --- service.Run integration with fake runner ---------------------------

// stubValidator lets us bypass the tool-lookup logic entirely so tests don't
// depend on node/tsc being installed.
type stubValidator struct {
	name     string
	minLevel Level
	applies  func(File) bool
	result   Result
}

func (s *stubValidator) Name() string        { return s.name }
func (s *stubValidator) MinLevel() Level     { return s.minLevel }
func (s *stubValidator) Applies(f File) bool { return s.applies(f) }
func (s *stubValidator) Validate(ctx context.Context, f File) Result {
	r := s.result
	r.File = f.Path
	return r
}

func TestService_Run_AppliesLevelGate(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/a.ts", "")

	lightOnly := &stubValidator{
		name: "light-only", minLevel: LevelLight,
		applies: func(File) bool { return true },
		result:  Result{Status: StatusPass},
	}
	fullOnly := &stubValidator{
		name: "full-only", minLevel: LevelFull,
		applies: func(File) bool { return true },
		result:  Result{Status: StatusPass},
	}

	svc := NewServiceWithValidators(Options{Level: LevelMedium}, []Validator{lightOnly, fullOnly})
	report, err := svc.Run(context.Background(), []string{dir})
	if err != nil {
		t.Fatal(err)
	}

	// At LevelMedium: lightOnly runs, fullOnly is gated out.
	if len(report.Results) != 1 {
		t.Fatalf("expected 1 result (gated), got %d: %+v", len(report.Results), report.Results)
	}
	if report.Results[0].Validator != "light-only" {
		t.Errorf("wrong validator ran: %q", report.Results[0].Validator)
	}
}

func TestService_Run_SkipsFileWithNoApplicableValidator(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/a.ts", "")

	nope := &stubValidator{
		name: "nope", minLevel: LevelLight,
		applies: func(File) bool { return false },
		result:  Result{Status: StatusPass},
	}

	svc := NewServiceWithValidators(Options{Level: LevelMedium}, []Validator{nope})
	report, err := svc.Run(context.Background(), []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Results) != 0 {
		t.Errorf("expected 0 results, got %d", len(report.Results))
	}
	if len(report.Skipped) != 1 {
		t.Errorf("expected 1 skipped file, got %d", len(report.Skipped))
	}
}

func TestService_Run_CollectsFailures(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/a.ts", "")
	writeFile(t, dir+"/b.ts", "")

	failer := &stubValidator{
		name: "failer", minLevel: LevelLight,
		applies: func(File) bool { return true },
		result:  Result{Status: StatusFail, Message: "nope"},
	}

	svc := NewServiceWithValidators(Options{Level: LevelMedium}, []Validator{failer})
	report, err := svc.Run(context.Background(), []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if !report.HasFailures() {
		t.Error("expected failures")
	}
	if report.Summary.Failed != 2 {
		t.Errorf("Failed = %d, want 2", report.Summary.Failed)
	}
}

// --- Level parsing ------------------------------------------------------

func TestParseLevel(t *testing.T) {
	cases := []struct {
		in   string
		want Level
		err  bool
	}{
		{"light", LevelLight, false},
		{"medium", LevelMedium, false},
		{"", LevelMedium, false},
		{"full", LevelFull, false},
		{"nope", 0, true},
	}
	for _, c := range cases {
		got, err := ParseLevel(c.in)
		if c.err {
			if err == nil {
				t.Errorf("ParseLevel(%q) expected error, got nil", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseLevel(%q) unexpected error: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseLevel(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
