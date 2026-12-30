// Package tickets hands Jira tickets to agents: it prepares the place an agent
// works in, writes the tickets to a folder it can read, and remembers what was
// sent where.
package tickets

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Place is where an agent works on a ticket.
type Place string

const (
	Worktree Place = "worktree" // a new branch in a folder of its own
	Branch   Place = "branch"   // a new branch in the project's folder
	Here     Place = "here"     // the project's folder as it is
)

// Workspace is a prepared place.
type Workspace struct {
	Dir    string `json:"dir"`
	Branch string `json:"branch"`
	Base   string `json:"base"`
	// Notes are things the user should know, such as a fetch that failed.
	Notes []string `json:"notes"`
}

func WorktreesDir() string { return filepath.Join(setup.ConfigDir(), "ticket-worktrees") }

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// BranchName suggests a branch for a ticket, such as tap-12-fix-the-header.
func BranchName(key, summary string) string {
	var b strings.Builder
	dash := true
	for _, r := range norm.NFD.String(strings.ToLower(summary)) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		case unicode.Is(unicode.Mn, r) || r == '\'' || r == '’':
		case !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	name := strings.ToLower(key)
	for _, word := range strings.Split(strings.Trim(b.String(), "-"), "-") {
		if word == "" || len(name)+1+len(word) > 60 {
			break
		}
		name += "-" + word
	}
	return name
}

// Bases lists the branches worth starting from: the likely ones on the remote,
// each with the local branch of the same name.
func Bases(root string, rules []codereview.Rule) []string {
	out := []string{}
	for _, ref := range codereview.Candidates(root, rules) {
		out = append(out, ref)
		if local, ok := strings.CutPrefix(ref, "origin/"); ok && hasBranch(root, local) {
			out = append(out, local)
		}
	}
	return out
}

func hasBranch(root, name string) bool {
	_, err := gitx.Git(root, "show-ref", "--verify", "--quiet", "refs/heads/"+name)
	return err == nil
}

// Changed reports whether the project has changes to tracked files that aren't
// committed.
func Changed(root string) (bool, error) {
	out, err := gitx.Git(root, "status", "--porcelain", "--untracked-files=no")
	return strings.TrimSpace(string(out)) != "", err
}

// Prepare makes the place ready. A branch that exists already is used as it is,
// so a ticket can be picked up again; nothing is ever reset or thrown away.
func Prepare(ctx context.Context, root string, place Place, branch, base string) (*Workspace, error) {
	if place == Here {
		return &Workspace{Dir: root, Branch: codereview.Branch(root), Notes: []string{}}, nil
	}
	if place != Worktree && place != Branch {
		return nil, fmt.Errorf("unknown place %q", place)
	}
	if !codereview.IsRepo(root) {
		return nil, errors.New(filepath.Base(root) + " isn't a git repo, so it can't have a branch: use the folder as it is")
	}
	branch = strings.TrimSpace(branch)
	if _, err := gitx.Git(root, "check-ref-format", "--branch", branch); err != nil || strings.HasPrefix(branch, "-") {
		return nil, fmt.Errorf("%q can't be a branch name", branch)
	}
	ws := &Workspace{Dir: root, Branch: branch, Base: base, Notes: []string{}}
	exists := hasBranch(root, branch)
	if place == Branch && codereview.Branch(root) == branch {
		ws.Notes = append(ws.Notes, "The project was on "+branch+" already.")
		return ws, nil
	}
	if place == Worktree {
		ws.Dir = filepath.Join(WorktreesDir(), unsafeName.ReplaceAllString(filepath.Base(root)+"-"+branch, "-"))
		if _, err := os.Stat(ws.Dir); err == nil {
			if codereview.Branch(ws.Dir) != branch || !sameRepo(root, ws.Dir) {
				return nil, fmt.Errorf("%s is in use for something else", ws.Dir)
			}
			ws.Notes = append(ws.Notes, "Used the worktree that "+branch+" has already.")
			return ws, nil
		}
	} else if changed, err := Changed(root); err != nil {
		return nil, err
	} else if changed {
		return nil, errors.New(filepath.Base(root) + " has changes that aren't committed. Commit or stash them first, or use a worktree")
	}
	if exists {
		ws.Notes = append(ws.Notes, "Used the branch "+branch+", which was there already.")
	} else {
		if base == "" || strings.HasPrefix(base, "-") {
			return nil, errors.New("pick the branch to start from")
		}
		if remote, ok := strings.CutPrefix(base, "origin/"); ok {
			if err := fetch(ctx, root, remote); err != nil {
				ws.Notes = append(ws.Notes, "Couldn't fetch "+base+", so the branch starts from the copy you had.")
			}
		}
	}
	var args []string
	if place == Worktree {
		if err := os.MkdirAll(WorktreesDir(), 0o755); err != nil {
			return nil, err
		}
		_, _ = gitx.Git(root, "worktree", "prune")
		if args = []string{"worktree", "add", ws.Dir, branch}; !exists {
			args = []string{"worktree", "add", "--no-track", "-b", branch, ws.Dir, base}
		}
	} else if args = []string{"switch", branch}; !exists {
		args = []string{"switch", "--no-track", "-c", branch, base}
	}
	if _, err := gitx.Git(root, args...); err != nil {
		return nil, err
	}
	if !exists {
		if err := codereview.RememberBase(root, branch, base); err != nil {
			ws.Notes = append(ws.Notes, "Couldn't remember "+base+" as the branch's base for code review.")
		}
	}
	return ws, nil
}

// fetch gets a branch from the remote with the user's own git login, and never
// stops to ask for one.
func fetch(ctx context.Context, root, branch string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "fetch", "--no-tags", "origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

func sameRepo(a, b string) bool {
	dir := func(root string) string {
		out, err := gitx.Git(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	d := dir(a)
	return d != "" && d == dir(b)
}

// RemoveWorktree deletes a worktree made here and keeps its branch. Git refuses
// when there are changes in it that aren't committed.
func RemoveWorktree(dir string) error {
	if filepath.Dir(filepath.Clean(dir)) != WorktreesDir() {
		return errors.New("that worktree wasn't made for a ticket")
	}
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	common, err := gitx.Git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	if out, err := gitx.Git(dir, "status", "--porcelain"); err != nil {
		return err
	} else if strings.TrimSpace(string(out)) != "" {
		return errors.New("the worktree has changes that aren't committed. Commit them or throw them away there first")
	}
	_, err = gitx.Git(strings.TrimSpace(string(common)), "worktree", "remove", dir)
	return err
}

// Branches lists a project's local branches for a ticket.
func Branches(root, key string) []string {
	out, err := gitx.Git(root, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(strings.Fields(string(out)), func(b string) bool { return !codereview.HasTicket(b, key) })
}

// LocalBranches lists a project's local branches, the one changed last first.
func LocalBranches(root string) []string {
	out, err := gitx.Git(root, "for-each-ref", "--sort=-committerdate", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return []string{}
	}
	return append([]string{}, strings.Fields(string(out))...)
}
