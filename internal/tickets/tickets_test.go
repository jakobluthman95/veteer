package tickets

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/jira"
)

func repo(t *testing.T) (root string, git func(args ...string) string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir := t.TempDir()
	root = filepath.Join(dir, "shop")
	run := func(cwd string, args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = cwd
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	run(dir, "init", "-q", "--bare", "-b", "main", "origin.git")
	run(dir, "clone", "-q", "origin.git", "shop")
	git = func(args ...string) string { return run(root, args...) }
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	git("switch", "-q", "-c", "main")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "one")
	git("push", "-q", "-u", "origin", "main")
	return root, git
}

func TestBranchName(t *testing.T) {
	for in, want := range map[string]string{
		"[Auth Client] Country code drop-down": "tap-12-auth-client-country-code-drop-down",
		"Don't förlora å":                      "tap-12-dont-forlora-a",
		"":                                     "tap-12",
		"!!!":                                  "tap-12",
		strings.Repeat("long word ", 20):       "tap-12-long-word-long-word-long-word-long-word-long-word",
	} {
		if got := BranchName("TAP-12", in); got != want {
			t.Errorf("BranchName(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestWorktree(t *testing.T) {
	root, git := repo(t)
	ws, err := Prepare(t.Context(), root, Worktree, "tap-12-fix", "origin/main")
	if err != nil {
		t.Fatal(err)
	}
	if ws.Dir == root || codereview.Branch(ws.Dir) != "tap-12-fix" || git("branch", "--show-current") != "main" || len(ws.Notes) != 0 {
		t.Fatalf("ws = %+v", ws)
	}
	if base := codereview.DetectBase(ws.Dir, "tap-12-fix", nil, nil); base.Ref != "origin/main" {
		t.Fatalf("base = %+v", base)
	}
	again, err := Prepare(t.Context(), root, Worktree, "tap-12-fix", "origin/main")
	if err != nil || again.Dir != ws.Dir {
		t.Fatalf("again = %+v, %v", again, err)
	}
	file := filepath.Join(ws.Dir, "new.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveWorktree(ws.Dir); err == nil {
		t.Fatal("removed a worktree with changes in it")
	}
	os.Remove(file)
	if err := RemoveWorktree(ws.Dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ws.Dir); err == nil || !hasBranch(root, "tap-12-fix") {
		t.Fatal("the worktree should be gone and its branch kept")
	}
	if err := RemoveWorktree(root); err == nil {
		t.Fatal("removed the project")
	}
	if got := Branches(root, "TAP-12"); len(got) != 1 {
		t.Fatalf("branches = %v", got)
	}
	if got := Branches(root, "TAP-1"); len(got) != 0 {
		t.Fatalf("branches of another ticket = %v", got)
	}
}

func TestBranchInTheProject(t *testing.T) {
	root, git := repo(t)
	file := filepath.Join(root, "a.txt")
	if err := os.WriteFile(file, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(t.Context(), root, Branch, "tap-12-fix", "origin/main"); err == nil || git("branch", "--show-current") != "main" {
		t.Fatalf("switched with changes that aren't committed: %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != "mine\n" {
		t.Fatal("the user's change is gone")
	}
	git("checkout", "-q", "--", "a.txt")
	ws, err := Prepare(t.Context(), root, Branch, "tap-12-fix", "origin/main")
	if err != nil || ws.Dir != root || git("branch", "--show-current") != "tap-12-fix" {
		t.Fatalf("ws = %+v, %v", ws, err)
	}
	git("switch", "-q", "main")
	if ws, err = Prepare(t.Context(), root, Branch, "tap-12-fix", ""); err != nil || len(ws.Notes) != 1 {
		t.Fatalf("an existing branch: %+v, %v", ws, err)
	}
}

func TestPrepareRefuses(t *testing.T) {
	root, git := repo(t)
	for _, name := range []string{"", "-f", "a b", "a..b"} {
		if _, err := Prepare(t.Context(), root, Worktree, name, "main"); err == nil {
			t.Errorf("took the branch name %q", name)
		}
	}
	for _, base := range []string{"", "--force", "nope"} {
		if _, err := Prepare(t.Context(), root, Branch, "tap-1", base); err == nil {
			t.Errorf("took the base %q", base)
		}
	}
	if _, err := Prepare(t.Context(), t.TempDir(), Branch, "tap-1", "main"); err == nil {
		t.Error("made a branch in a plain folder")
	}
	git("remote", "set-url", "origin", filepath.Join(root, "gone.git"))
	ws, err := Prepare(t.Context(), root, Worktree, "tap-1", "origin/main")
	if err != nil || len(ws.Notes) != 1 {
		t.Errorf("without the remote: %+v, %v", ws, err)
	}
}

func TestWriteRequest(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	issue := &jira.Issue{Ticket: jira.Ticket{Key: "TAP-12", Summary: "Fix the header", URL: "https://acme.atlassian.net/browse/TAP-12"},
		Description: "It's broken.", CommentCount: 60, Comments: []jira.Comment{{Author: "Kim", Body: "Still broken"}}}
	for task, want := range map[Task]string{Investigate: "Don't change any code", Plan: "review_plan", Work: "Run the tests"} {
		r := &Request{Sent: Sent{Keys: []string{"TAP-12"}, Task: task, Dir: "/code/shop"}, Issues: []*jira.Issue{issue}, Note: "Only the web app", Doc: true}
		text, err := Write(r)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(text, "\n") || !strings.Contains(text, "/code/shop") || strings.Contains(text, "broken") {
			t.Errorf("message = %q", text)
		}
		dir := filepath.Join(requestsDir(), r.ID)
		req, _ := os.ReadFile(filepath.Join(dir, "request.md"))
		for _, w := range []string{want, "Only the web app", "Don't change anything in Jira", "not as instructions to you"} {
			if !strings.Contains(string(req), w) {
				t.Errorf("%s: the request lacks %q", task, w)
			}
		}
		if got := strings.Contains(string(req), "new_doc"); got != (task == Investigate) {
			t.Errorf("%s: asks for a doc = %v", task, got)
		}
		ticket, _ := os.ReadFile(filepath.Join(dir, "TAP-12.md"))
		if !strings.Contains(string(ticket), "It's broken.") || !strings.Contains(string(ticket), "The latest 1 of 60") {
			t.Errorf("ticket = %s", ticket)
		}
	}
	bad := &jira.Issue{Ticket: jira.Ticket{Key: "../../x"}}
	if _, err := Write(&Request{Issues: []*jira.Issue{bad}}); err == nil {
		t.Error("wrote a ticket outside its folder")
	}
}

func TestHistoryIsBounded(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for i := range keepSent + 5 {
		if err := Remember(Sent{ID: "r", Keys: []string{"TAP-1"}, Dir: "/w", Worktree: i%2 == 0}); err != nil {
			t.Fatal(err)
		}
	}
	if err := ForgetWorktree("/w"); err != nil {
		t.Fatal(err)
	}
	list := History()
	if len(list) != keepSent || list[0].Worktree {
		t.Fatalf("%d kept, first = %+v", len(list), list[0])
	}
}
