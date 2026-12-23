package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	prreview "github.com/jakobluthman95/dogumentor/internal/pr-review"
	"github.com/jakobluthman95/dogumentor/internal/preview"
)

func TestImportedPullRequestSharesSetupFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	source := filepath.Join(t.TempDir(), "shop")
	worktree := filepath.Join(prreview.WorktreesDir(), "shop-pr-1")
	b, _ := json.Marshal(map[string]any{"shop#1": map[string]any{"source": source, "worktree": worktree}})
	if err := os.MkdirAll(worktree, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(prreview.WorktreesDir()), "pr-imports.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	at := func(root string) (string, string) {
		return setupFor(root, preview.App{Dir: filepath.Join(root, "apps", "site"), Framework: "vue"})
	}
	own, _ := at(source)
	shared, home := at(worktree)
	if own != shared || home != source {
		t.Errorf("the project's is %s, the pull request's %s (from %s)", own, shared, home)
	}
	if other, home := at(filepath.Join(t.TempDir(), "other")); other == own || home == source {
		t.Errorf("another project got %s (from %s)", other, home)
	}
}
