package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/settings"
)

func workspace(t *testing.T) (*TerminalService, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := newTerminalService(nil)
	s.dir = filepath.Join(base, "docs")
	root := filepath.Join(base, "shop")
	put(t, filepath.Join(s.dir, "shop", "ABC-123-cart.md"), "# Cart\n\nText\n")
	put(t, filepath.Join(root, "src", "cart.ts"), "a\nb\n")
	put(t, filepath.Join(root, "src", "one", "index.ts"), "a\n")
	put(t, filepath.Join(root, "src", "two", "index.ts"), "a\n")
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "remote", "add", "origin", "https://github.com/acme/shop.git")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "first")
	git(t, root, "checkout", "-q", "-b", "abc-123-cart")
	return s, root
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestLinksInOutput(t *testing.T) {
	s, root := workspace(t)
	got := map[string]TerminalLink{}
	refs := []string{"src/cart.ts:12:3", "cart.ts", "index.ts", "src/cart.ts(7,2)", "nope.ts:1", "ABC-123", "UTF-8", "#42", "shop/ABC-123-cart.md", "src"}
	for _, l := range s.Links(filepath.Join(root, "src"), refs) {
		got[l.Text] = l
	}
	cart := filepath.Join(root, "src", "cart.ts")
	for ref, line := range map[string]int{"src/cart.ts:12:3": 12, "cart.ts": 0, "src/cart.ts(7,2)": 7} {
		if l := got[ref]; l.Kind != LinkFile || l.Path != cart || l.Line != line || l.File != "src/cart.ts" || l.Root != root {
			t.Errorf("%s: %+v", ref, l)
		}
	}
	for _, ref := range []string{"index.ts", "nope.ts:1", "UTF-8", "src"} {
		if l, ok := got[ref]; ok {
			t.Errorf("%s points to %+v", ref, l)
		}
	}
	if l := got["ABC-123"]; l.Kind != LinkTicket || len(l.Docs) != 1 || l.Docs[0].Title != "Cart" || l.Docs[0].Own {
		t.Errorf("ticket: %+v", l)
	}
	if l := got["#42"]; l.Kind != LinkPR || l.Repo != "acme/shop" || l.Number != 42 {
		t.Errorf("pull request: %+v", l)
	}
	if l := got["shop/ABC-123-cart.md"]; l.Kind != LinkDoc || l.Ref != "shop/ABC-123-cart.md" {
		t.Errorf("doc: %+v", l)
	}
	if err := s.OpenFile("cart.ts", 1); err == nil {
		t.Error("opened a path that isn't complete")
	}
}

func TestChangesInATerminalsProject(t *testing.T) {
	s, root := workspace(t)
	p := s.Place(filepath.Join(root, "src"))
	if p.Root != root || p.Project != "shop" || p.Branch != "abc-123-cart" || p.Ticket != "ABC-123" {
		t.Fatalf("got %+v", p)
	}
	put(t, filepath.Join(root, "src", "cart.ts"), "a\nc\n")
	git(t, root, "commit", "-qam", "second")
	put(t, filepath.Join(root, "new.ts"), "x\n")
	now, err := s.Changes(root, false)
	if err != nil || len(now.Files) != 1 || now.Files[0].Path != "new.ts" || now.Files[0].Modified.IsZero() {
		t.Fatalf("got %+v %v", now, err)
	}
	all, err := s.Changes(root, true)
	if err != nil || len(all.Files) != 2 || all.Base != "main" {
		t.Fatalf("got %+v %v", all, err)
	}
	if _, err := s.Changes(t.TempDir(), false); err == nil {
		t.Error("a folder outside every project has changes")
	}
}

func TestSavingOutput(t *testing.T) {
	s, root := workspace(t)
	n := OutputNote{Dir: root, Title: "Failing cart test", Ticket: "abc-123", Note: "Since today.", Output: "\nFAIL  \n```\ncode\n"}
	rel, err := s.SaveOutput(n)
	if err != nil || rel != "shop/ABC-123-failing-cart-test.md" {
		t.Fatal(rel, err)
	}
	read := func() string {
		b, err := os.ReadFile(filepath.Join(s.dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read(); !strings.Contains(got, "Since today.\n\n````text\nFAIL\n```\ncode\n````") || !docs.IsCreated(s.dir, rel) {
		t.Fatal(got)
	}
	if _, err := s.SaveOutput(n); err == nil {
		t.Error("wrote over a doc")
	}
	n.Doc, n.Title = rel, "Next run"
	if _, err := s.SaveOutput(n); err != nil || !strings.HasSuffix(read(), "````\n") || !strings.Contains(read(), "\n## Next run\n") {
		t.Fatal(err, read())
	}
	n.Doc = "shop/ABC-123-cart.md"
	if _, err := s.SaveOutput(n); err == nil {
		t.Error("changed a doc someone else wrote")
	}
}

func TestSnippets(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := newTerminalService(nil)
	if o := options(settings.Terminal{}); len(o.Snippets) != len(bundledSnippets) {
		t.Fatalf("got %+v", o.Snippets)
	}
	if _, err := s.SetSnippets([]settings.Snippet{{Name: " ", Text: "x"}}); err == nil {
		t.Error("saved a prompt without a name")
	}
	if o, err := s.SetSnippets([]settings.Snippet{}); err != nil || len(o.Snippets) != 0 {
		t.Fatal("removing all brought them back:", o.Snippets, err)
	}
	if o, err := s.SetSnippets(nil); err != nil || len(o.Snippets) != len(bundledSnippets) {
		t.Fatal(o.Snippets, err)
	}
}

func TestFollowedFile(t *testing.T) {
	s, root := workspace(t)
	put(t, filepath.Join(root, ".env"), "KEY=secret\n")
	outside := filepath.Join(filepath.Dir(root), "other.txt")
	put(t, outside, "x\n")
	if err := os.Symlink(outside, filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, ".env"), filepath.Join(root, "plain.txt")); err != nil {
		t.Fatal(err)
	}
	if got := s.Followed(filepath.Join(root, "src"), filepath.Join(root, "src", "cart.ts")); got != (FollowedFile{File: "src/cart.ts", Text: "a\nb\n"}) {
		t.Fatalf("%+v", got)
	}
	for _, f := range []string{".env", "plain.txt", "link.txt", "gone.ts", "src", "../other.txt"} {
		if got := s.Followed(root, filepath.Join(root, f)); got != (FollowedFile{}) {
			t.Errorf("%s is shown: %+v", f, got)
		}
	}
}
