package hook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitRepo returns a tempdir set up as a minimal git repo (just a .git dir —
// we don't need a real working tree for these tests).
func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestInstall_NativeFlavour_FreshRepo(t *testing.T) {
	repo := gitRepo(t)

	res, err := Install(Options{ProjectPath: repo, Flavour: FlavourNative})
	if err != nil {
		t.Fatal(err)
	}
	if res.Flavour != FlavourNative {
		t.Errorf("flavour = %q, want native", res.Flavour)
	}
	if res.Overwrote {
		t.Error("fresh repo should not report overwrote=true")
	}

	data, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	wants := []string{
		managedMarker,
		"qates verify --level medium",
		"git diff --cached",
	}
	for _, w := range wants {
		if !strings.Contains(content, w) {
			t.Errorf("hook missing %q", w)
		}
	}
}

func TestInstall_HuskyFlavour(t *testing.T) {
	repo := gitRepo(t)
	// Create .husky/ so auto-detect would also pick it, but we pass explicitly here.
	if err := os.MkdirAll(filepath.Join(repo, ".husky"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Install(Options{ProjectPath: repo, Flavour: FlavourHusky, Level: "full"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(res.Path, filepath.Join(".husky", "pre-commit")) {
		t.Errorf("husky hook path wrong: %s", res.Path)
	}

	data, _ := os.ReadFile(res.Path)
	if !strings.Contains(string(data), "qates verify --level full") {
		t.Errorf("husky hook didn't use level=full, got:\n%s", string(data))
	}
}

func TestInstall_AutoPicksHuskyWhenPresent(t *testing.T) {
	repo := gitRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".husky"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Install(Options{ProjectPath: repo, Flavour: FlavourAuto})
	if err != nil {
		t.Fatal(err)
	}
	if res.Flavour != FlavourHusky {
		t.Errorf("auto with .husky present should pick husky, got %q", res.Flavour)
	}
}

func TestInstall_AutoFallsBackToNative(t *testing.T) {
	repo := gitRepo(t)

	res, err := Install(Options{ProjectPath: repo, Flavour: FlavourAuto})
	if err != nil {
		t.Fatal(err)
	}
	if res.Flavour != FlavourNative {
		t.Errorf("auto without .husky should pick native, got %q", res.Flavour)
	}
}

func TestInstall_RejectsNonGitRepo(t *testing.T) {
	dir := t.TempDir() // no .git/
	_, err := Install(Options{ProjectPath: dir})
	if err == nil {
		t.Error("expected error for non-git directory")
	}
}

func TestInstall_RefusesToOverwriteUserHook(t *testing.T) {
	repo := gitRepo(t)
	hookPath := filepath.Join(repo, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
		t.Fatal(err)
	}
	userScript := "#!/bin/sh\necho 'my custom hook'\n"
	if err := os.WriteFile(hookPath, []byte(userScript), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := Install(Options{ProjectPath: repo, Flavour: FlavourNative})
	if err == nil {
		t.Fatal("expected error when overwriting a user-authored hook")
	}

	// User hook must be untouched.
	data, _ := os.ReadFile(hookPath)
	if string(data) != userScript {
		t.Error("user hook was modified — Install must refuse without --force")
	}
}

func TestInstall_ForceOverwritesUserHook(t *testing.T) {
	repo := gitRepo(t)
	hookPath := filepath.Join(repo, ".git", "hooks", "pre-commit")
	_ = os.MkdirAll(filepath.Dir(hookPath), 0o755)
	_ = os.WriteFile(hookPath, []byte("#!/bin/sh\necho 'mine'\n"), 0o755)

	res, err := Install(Options{ProjectPath: repo, Flavour: FlavourNative, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Overwrote {
		t.Error("expected Overwrote=true with --force")
	}
	data, _ := os.ReadFile(hookPath)
	if !strings.Contains(string(data), managedMarker) {
		t.Error("managed marker should be in the new hook")
	}
}

func TestInstall_OverwritesManagedHookSilently(t *testing.T) {
	repo := gitRepo(t)

	// First install.
	if _, err := Install(Options{ProjectPath: repo, Flavour: FlavourNative}); err != nil {
		t.Fatal(err)
	}
	// Second install without --force: should succeed because the existing
	// hook is ours (managed marker).
	res, err := Install(Options{ProjectPath: repo, Flavour: FlavourNative, Level: "full"})
	if err != nil {
		t.Fatalf("reinstall should succeed on a managed hook: %v", err)
	}
	if !res.Overwrote {
		t.Error("reinstall on managed hook should report Overwrote=true")
	}
	data, _ := os.ReadFile(res.Path)
	if !strings.Contains(string(data), "--level full") {
		t.Error("reinstall should have upgraded level to full")
	}
}

func TestInstall_RejectsInvalidLevel(t *testing.T) {
	repo := gitRepo(t)
	_, err := Install(Options{ProjectPath: repo, Flavour: FlavourNative, Level: "deluxe"})
	if err == nil {
		t.Error("expected error for invalid level")
	}
}

func TestUninstall_RemovesManagedHook(t *testing.T) {
	repo := gitRepo(t)
	res, err := Install(Options{ProjectPath: repo, Flavour: FlavourNative})
	if err != nil {
		t.Fatal(err)
	}

	if err := Uninstall(Options{ProjectPath: repo}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(res.Path); !os.IsNotExist(err) {
		t.Errorf("expected hook to be gone, stat err = %v", err)
	}
}

func TestUninstall_LeavesUserHookAlone(t *testing.T) {
	repo := gitRepo(t)
	hookPath := filepath.Join(repo, ".git", "hooks", "pre-commit")
	_ = os.MkdirAll(filepath.Dir(hookPath), 0o755)
	userScript := "#!/bin/sh\necho 'mine'\n"
	_ = os.WriteFile(hookPath, []byte(userScript), 0o755)

	if err := Uninstall(Options{ProjectPath: repo}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(hookPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != userScript {
		t.Error("user-authored hook should be untouched by uninstall")
	}
}

// TestHookTemplates_DoNotSuggestBrokenInstall pins the install hint the
// generated hook prints when `qates` is missing from PATH.
//
// Background: the original hint was
//
//	go install github.com/FacundoPasqua/qates/cmd/qates@latest
//
// Historically that command was broken because the go.mod module path
// pointed at a host (Sobee-Project scaffold) that did not match the
// public repo. The module has since been renamed to
// github.com/FacundoPasqua/qates, but `go install` still fails because
// we do not publish tagged releases yet — the hook must not suggest a
// command we know will 404 from a fresh machine. Printing a broken
// command in a hook that's meant to help the dev is worse than printing
// nothing: it burns credibility in demos.
//
// The hint must NOT prescribe `go install`, and it MUST point to
// somewhere the dev can read the current install steps (the README).
// The README can evolve without rebuilding binaries.
func TestHookTemplates_DoNotSuggestBrokenInstall(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"native", renderNativeHook("medium")},
		{"husky", renderHuskyHook("medium")},
	}

	const brokenHint = "go install github.com/FacundoPasqua/qates/cmd/qates@latest"
	const readmePointer = "github.com/FacundoPasqua/Qates"

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if strings.Contains(c.content, brokenHint) {
				t.Errorf("%s hook still prints the broken `go install` command — "+
					"that path is not resolvable and breaks trust when devs try it", c.name)
			}
			if !strings.Contains(c.content, readmePointer) {
				t.Errorf("%s hook should point at the canonical repo README so the "+
					"install instructions stay current; got:\n%s", c.name, c.content)
			}
		})
	}
}

func TestIsManagedHook(t *testing.T) {
	if !isManagedHook("prelude\n" + managedMarker + "\nmore") {
		t.Error("managed marker should be recognised")
	}
	if isManagedHook("#!/bin/sh\necho hi\n") {
		t.Error("plain script should not be recognised as managed")
	}
}
