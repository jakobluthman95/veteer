package tickets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

// Progress is how far the work on a ticket has come, as far as this computer
// and GitHub know.
type Progress struct {
	Root    string `json:"root"`
	Project string `json:"project"`
	// Dir is where the branch is checked out, or "" when it isn't.
	Dir string `json:"dir"`
	// Branch is "" when only the project is known.
	Branch string `json:"branch"`
	// Linked: the user picked the branch.
	Linked bool `json:"linked"`
	// Stage is the furthest step: "started", "changes", "reviewed", "draft",
	// "open", "changes-requested", "approved", "merged", "closed" or "".
	Stage string `json:"stage"`
	// Commits the branch has on top of its base, and changed files that
	// aren't committed.
	Commits     int `json:"commits"`
	Uncommitted int `json:"uncommitted"`
	// Reviewed is when the changes were last reviewed in Dogumentor.
	Reviewed time.Time        `json:"reviewed,omitzero"`
	Pull     *codereview.Pull `json:"pull"`

	started time.Time
}

// Link is a branch the user picked for a ticket.
type Link struct {
	Root   string `json:"root"`
	Branch string `json:"branch"`
}

func linksFile() string { return filepath.Join(requestsDir(), "branches.json") }

// Links are the branches the user picked, by ticket.
func Links() map[string]Link {
	sentMu.Lock()
	defer sentMu.Unlock()
	return links()
}

func links() map[string]Link {
	out := map[string]Link{}
	if b, err := os.ReadFile(linksFile()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// SetLink picks the branch of a ticket, or lets Dogumentor find it again when
// the branch is "".
func SetLink(key string, l Link) error {
	if l.Branch = strings.TrimSpace(l.Branch); l.Branch != "" {
		if _, err := gitx.Git(l.Root, "check-ref-format", "--branch", l.Branch); err != nil || strings.HasPrefix(l.Branch, "-") {
			return errors.New("that can't be a branch name")
		}
	}
	sentMu.Lock()
	defer sentMu.Unlock()
	all := links()
	if l.Branch == "" {
		delete(all, key)
	} else {
		all[key] = l
	}
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(requestsDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(linksFile(), append(b, '\n'), 0o600)
}

var ticketInBranch = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])([a-z][a-z0-9_]*-[0-9]+)`)

type project struct {
	branches map[string]string // the branch changed last, by ticket
	shared   []string          // branches others are merged into
	checked  map[string]string // the folder each branch is checked out in
}

func readProject(root string, rules []codereview.Rule) *project {
	p := &project{branches: map[string]string{}, checked: map[string]string{}}
	for _, ref := range codereview.Candidates(root, rules) {
		if name := strings.TrimPrefix(ref, "origin/"); !ticketInBranch.MatchString(name) {
			p.shared = append(p.shared, name)
		}
	}
	out, _ := gitx.Git(root, "for-each-ref", "--sort=-committerdate", "--format=%(refname:short)", "refs/heads")
	for b := range strings.FieldsSeq(string(out)) {
		for _, m := range ticketInBranch.FindAllStringSubmatch(b, -1) {
			if key := strings.ToUpper(m[1]); p.branches[key] == "" {
				p.branches[key] = b
			}
		}
	}
	for _, dir := range append([]string{root}, codereview.Worktrees(root)...) {
		if b := codereview.Branch(dir); b != "" {
			p.checked[b] = dir
		}
	}
	return p
}

// Track finds the branch of each ticket and how far the work on it is. A
// ticket nothing is known about is left out. The pull requests aren't looked
// up here.
func Track(keys, roots []string, rules func(root string) []codereview.Rule) map[string]*Progress {
	sent, picked, projects := History(), Links(), map[string]*project{}
	at := func(root string) *project {
		if projects[root] == nil {
			projects[root] = readProject(root, rules(root))
		}
		return projects[root]
	}
	roots = slices.DeleteFunc(slices.Clone(roots), func(r string) bool { return !codereview.IsRepo(r) })
	out := map[string]*Progress{}
	for _, key := range keys {
		var p *Progress
		if l, ok := picked[key]; ok && slices.Contains(roots, l.Root) {
			p = &Progress{Root: l.Root, Branch: l.Branch, Linked: true}
		}
		for _, s := range sent {
			if s.Task != Work || !slices.Contains(s.Keys, key) {
				continue
			}
			root := s.root(roots)
			if root == "" {
				continue
			}
			if p != nil {
				if p.started.IsZero() && p.Root == root {
					p.started = s.Created
				}
				if p.Branch != "" {
					break
				}
			} else {
				p = &Progress{Root: root, started: s.Created}
			}
			branch := s.Branch
			if s.Worktree {
				// The agent may have renamed the branch or switched to another.
				if now := codereview.Branch(s.Dir); now != "" {
					branch = now
				}
			}
			if !slices.Contains(at(root).shared, branch) && p.Root == root {
				p.Branch = branch
			}
		}
		if p == nil || p.Branch == "" {
			for _, root := range roots {
				if b := at(root).branches[key]; b != "" && (p == nil || p.Root == root) {
					if p == nil {
						p = &Progress{Root: root}
					}
					p.Branch = b
					break
				}
			}
		}
		if p == nil {
			continue
		}
		p.Project = filepath.Base(p.Root)
		if p.Branch != "" {
			p.Dir = at(p.Root).checked[p.Branch]
			p.count(rules(p.Root))
		}
		out[key] = p
	}
	return out
}

// root is the project a request was for. Older requests only have its name.
func (s Sent) root(roots []string) string {
	for _, r := range roots {
		if r == s.Root || s.Root == "" && filepath.Base(r) == s.Project {
			return r
		}
	}
	return ""
}

func (p *Progress) count(rules []codereview.Rule) {
	if p.Dir != "" {
		if out, err := gitx.Git(p.Dir, "status", "--porcelain"); err == nil {
			p.Uncommitted = len(strings.Split(strings.TrimSpace(string(out)), "\n"))
			if strings.TrimSpace(string(out)) == "" {
				p.Uncommitted = 0
			}
		}
	}
	at := p.Dir
	if at == "" {
		at = p.Root
	}
	base := codereview.DetectBase(at, p.Branch, nil, rules).Ref
	if out, err := gitx.Git(p.Root, "rev-list", "--count", base+"..refs/heads/"+p.Branch); err == nil {
		p.Commits, _ = strconv.Atoi(strings.TrimSpace(string(out)))
	}
}

// Has reports whether the branch has the commit, and the work started before
// the time given.
func (p *Progress) Has(commit string, at time.Time) bool {
	if p.Branch == "" || commit == "" || strings.HasPrefix(commit, "-") || at.Before(p.started) {
		return false
	}
	_, err := gitx.Git(p.Root, "merge-base", "--is-ancestor", commit, "refs/heads/"+p.Branch)
	return err == nil
}

// Settle works out the stage from the rest.
func (p *Progress) Settle() {
	switch {
	case p.Pull != nil && p.Pull.State == "merged":
		p.Stage = "merged"
	case p.Pull != nil && p.Pull.State == "closed":
		p.Stage = "closed"
	case p.Pull != nil && p.Pull.Draft:
		p.Stage = "draft"
	case p.Pull != nil && p.Pull.Review == "approved":
		p.Stage = "approved"
	case p.Pull != nil && p.Pull.Review == "changes":
		p.Stage = "changes-requested"
	case p.Pull != nil:
		p.Stage = "open"
	case !p.Reviewed.IsZero():
		p.Stage = "reviewed"
	case p.Commits > 0 || p.Uncommitted > 0:
		p.Stage = "changes"
	case !p.started.IsZero():
		p.Stage = "started"
	default:
		p.Stage = ""
	}
}
