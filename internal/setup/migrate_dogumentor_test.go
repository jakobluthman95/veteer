package setup

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestMigrateDogumentorConfig(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("VTR_ENV_FILE", "")
	oldDir, newDir := filepath.Join(base, "dogumentor"), filepath.Join(base, "veteer")
	write(t, filepath.Join(oldDir, ".env"), "DGM_DIR=~/docs\n# DGM_REPOS_DIR=~/src\nNOTION_API_TOKEN=DGM_x\n")
	write(t, filepath.Join(oldDir, "settings.json"), `{"a":1}`)

	source := filepath.Join(base, "src")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, source, "init", "-q")
	run(t, source, "commit", "-q", "--allow-empty", "-m", "one")
	oldTree := filepath.Join(oldDir, "pr-worktrees", "src-pr-7")
	run(t, source, "worktree", "add", "-q", "-b", "dogumentor/pr-7", oldTree)
	b, _ := json.Marshal(map[string]any{"o/r#7": map[string]any{"source": source, "worktree": oldTree, "number": 7, "title": "a <b>"}})
	write(t, filepath.Join(oldDir, "pr-imports.json"), string(b))

	notes := MigrateConfig()
	if len(notes) != 1 || !strings.Contains(notes[0], "moved Dogumentor's settings") {
		t.Fatalf("notes = %v", notes)
	}
	env, _ := os.ReadFile(filepath.Join(newDir, ".env"))
	if string(env) != "VTR_DIR=~/docs\n# VTR_REPOS_DIR=~/src\nNOTION_API_TOKEN=DGM_x\n" {
		t.Fatalf(".env:\n%s", env)
	}
	newTree := filepath.Join(newDir, "pr-worktrees", "src-pr-7")
	var imports map[string]map[string]any
	b, _ = os.ReadFile(filepath.Join(newDir, "pr-imports.json"))
	if err := json.Unmarshal(b, &imports); err != nil {
		t.Fatal(err)
	}
	if imp := imports["o/r#7"]; imp["worktree"] != newTree || imp["title"] != "a <b>" || imp["number"] != 7.0 {
		t.Fatalf("import = %v", imp)
	}
	if list := run(t, source, "worktree", "list", "--porcelain"); !strings.Contains(list, "worktree "+newTree+"\n") {
		t.Fatalf("git doesn't know the new place:\n%s", list)
	}
	for _, tree := range []string{newTree, oldTree} {
		if got := strings.TrimSpace(run(t, tree, "branch", "--show-current")); got != "dogumentor/pr-7" {
			t.Fatalf("%s is on %q", tree, got)
		}
	}
	if notes := MigrateConfig(); len(notes) != 0 {
		t.Fatalf("second run should do nothing: %v", notes)
	}
}

func TestMigrateDogumentorNeverOverwrites(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("VTR_ENV_FILE", "")
	write(t, filepath.Join(base, "dogumentor", "settings.json"), "old")
	write(t, filepath.Join(base, "veteer", "settings.json"), "new")
	if notes := MigrateConfig(); len(notes) != 0 {
		t.Fatalf("notes = %v", notes)
	}
	for dir, want := range map[string]string{"dogumentor": "old", "veteer": "new"} {
		if b, _ := os.ReadFile(filepath.Join(base, dir, "settings.json")); string(b) != want {
			t.Errorf("%s = %q", dir, b)
		}
	}
}

func TestMigrateDogumentorDocsData(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".dogumentor", "created.json"), "{}")
	write(t, filepath.Join(dir, ".dogumentor", "history", "a.md", "1.md"), "x")
	if notes := MigrateDocsDir(dir); len(notes) != 1 || !strings.Contains(notes[0], "Dogumentor's data") {
		t.Fatalf("notes = %v", notes)
	}
	for _, p := range []string{"created.json", "history/a.md/1.md"} {
		if _, err := os.Stat(filepath.Join(dir, ".veteer", p)); err != nil {
			t.Error(err)
		}
	}
	if exists(filepath.Join(dir, ".dogumentor")) {
		t.Error("the old folder should be gone")
	}
}

func TestOldVariablesStillWork(t *testing.T) {
	t.Setenv("DGM_DIR", "/old")
	t.Setenv("DGM_REPOS_DIR", "/repos")
	t.Setenv("VTR_DIR", "/new")
	t.Setenv("VTR_REPOS_DIR", "")
	os.Unsetenv("VTR_REPOS_DIR")
	AdoptOldEnv()
	if os.Getenv("VTR_DIR") != "/new" || os.Getenv("VTR_REPOS_DIR") != "/repos" {
		t.Fatalf("VTR_DIR=%q VTR_REPOS_DIR=%q", os.Getenv("VTR_DIR"), os.Getenv("VTR_REPOS_DIR"))
	}
	file := filepath.Join(t.TempDir(), "env")
	write(t, file, "DGM_DIR=/a\nOTHER=b\n")
	values, _, err := parseEnvFile(file)
	if err != nil || values["VTR_DIR"] != "/a" || values["OTHER"] != "b" {
		t.Fatalf("values = %v, %v", values, err)
	}
	t.Setenv("VTR_ENV_FILE", file)
	if err := SetDocsDirSetting("/c"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "VTR_DIR=/c\nOTHER=b\n" {
		t.Fatalf("file:\n%s", b)
	}
}
