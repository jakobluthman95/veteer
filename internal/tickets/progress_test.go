package tickets

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
)

func noRules(string) []codereview.Rule { return nil }

func TestTrack(t *testing.T) {
	root, git := repo(t)
	track := func(key string) *Progress {
		p := Track([]string{key}, []string{root}, noRules)[key]
		if p != nil {
			p.Settle()
		}
		return p
	}
	ws, err := Prepare(t.Context(), root, Worktree, "tap-12-fix", "origin/main")
	if err != nil {
		t.Fatal(err)
	}
	send := func(s Sent) {
		t.Helper()
		if s.Created.IsZero() {
			s.Created = time.Now().Add(-time.Minute)
		}
		if err := Remember(s); err != nil {
			t.Fatal(err)
		}
	}
	send(Sent{ID: "1", Keys: []string{"TAP-12"}, Task: Work, Project: "shop", Dir: ws.Dir, Branch: ws.Branch, Worktree: true})
	if p := track("TAP-12"); p == nil || p.Stage != "started" || p.Branch != "tap-12-fix" || p.Dir == "" || p.Root != root {
		t.Fatalf("just sent: %+v", p)
	}
	if err := os.WriteFile(filepath.Join(ws.Dir, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if p := track("TAP-12"); p.Stage != "changes" || p.Uncommitted != 1 || p.Commits != 0 {
		t.Errorf("a new file: %+v", p)
	}
	git("-C", ws.Dir, "add", ".")
	git("-C", ws.Dir, "commit", "-qm", "work")
	git("-C", ws.Dir, "branch", "-m", "renamed-by-the-agent")
	p := track("TAP-12")
	if p.Branch != "renamed-by-the-agent" || p.Commits != 1 || p.Uncommitted != 0 {
		t.Errorf("a renamed branch: %+v", p)
	}
	head := git("-C", ws.Dir, "rev-parse", "HEAD")
	if !p.Has(head, time.Now()) || p.Has(head, time.Now().Add(-time.Hour)) || p.Has("0000000000000000000000000000000000000000", time.Now()) {
		t.Error("told reviews apart wrongly")
	}

	send(Sent{ID: "2", Keys: []string{"TAP-13"}, Task: Work, Project: "shop", Root: root, Dir: root, Branch: "main"})
	if p := track("TAP-13"); p == nil || p.Branch != "" || p.Stage != "started" {
		t.Errorf("on main, the branch says nothing: %+v", p)
	}
	send(Sent{ID: "3", Keys: []string{"TAP-14"}, Task: Investigate, Project: "shop", Root: root, Dir: root, Branch: "main"})
	if p := track("TAP-14"); p != nil {
		t.Errorf("an investigation isn't progress: %+v", p)
	}
	git("branch", "fix/tap-15-by-hand")
	if p := track("TAP-15"); p == nil || p.Branch != "fix/tap-15-by-hand" || p.Stage != "" {
		t.Errorf("a branch made elsewhere: %+v", p)
	}
	if p := track("TAP-1"); p != nil {
		t.Errorf("TAP-1 isn't TAP-12: %+v", p)
	}

	git("branch", "other-name")
	if err := SetLink("TAP-12", Link{Root: root, Branch: "other-name"}); err != nil {
		t.Fatal(err)
	}
	if p := track("TAP-12"); p.Branch != "other-name" || !p.Linked {
		t.Errorf("the user's pick: %+v", p)
	}
	if err := SetLink("TAP-12", Link{Root: root, Branch: "--bad"}); err == nil {
		t.Error("took a bad branch name")
	}
	if err := SetLink("TAP-12", Link{}); err != nil || len(Links()) != 0 {
		t.Errorf("not cleared: %v", err)
	}
}

func TestSettle(t *testing.T) {
	for want, p := range map[string]Progress{
		"merged":            {Pull: &codereview.Pull{State: "merged", Review: "approved"}},
		"closed":            {Pull: &codereview.Pull{State: "closed"}},
		"draft":             {Pull: &codereview.Pull{State: "open", Draft: true}},
		"approved":          {Pull: &codereview.Pull{State: "open", Review: "approved"}},
		"changes-requested": {Pull: &codereview.Pull{State: "open", Review: "changes"}},
		"open":              {Pull: &codereview.Pull{State: "open", Review: "required"}, Reviewed: time.Now()},
		"reviewed":          {Reviewed: time.Now(), Commits: 2},
	} {
		if p.Settle(); p.Stage != want {
			t.Errorf("%s: %s", want, p.Stage)
		}
	}
}
