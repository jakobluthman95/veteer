package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/jira"
	prreview "github.com/jakobluthman95/dogumentor/internal/pr-review"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/tickets"
)

const (
	pullsStale   = time.Minute
	pullsAtATime = 40
)

// findPulls asks GitHub; development builds can replace it.
var findPulls = codereview.FindPulls

// pullCheck is what GitHub said about a project's branches, and when.
type pullCheck struct {
	at    time.Time
	found map[codereview.PullQuery]codereview.Pull
	asked map[codereview.PullQuery]bool
}

// Track looks at how far the work on the tickets is, in the background. The
// page gets an event when something changed.
func (s *TicketService) Track() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tracking {
		s.trackAgain = true
		return
	}
	s.tracking = true
	go func() {
		for {
			s.track()
			s.mu.Lock()
			if !s.trackAgain {
				s.tracking = false
				s.mu.Unlock()
				return
			}
			s.trackAgain = false
			s.mu.Unlock()
		}
	}()
}

func (s *TicketService) track() {
	keys := s.trackedKeys()
	next := tickets.Track(keys, listedRepos(), rulesFor)
	s.addReviews(next)
	problem := s.addPulls(next)
	for _, p := range next {
		p.Settle()
	}
	s.mu.Lock()
	same := problem == s.githubProblem && reflect.DeepEqual(next, s.progress)
	s.progress, s.githubProblem = next, problem
	s.mu.Unlock()
	if !same {
		s.emit()
	}
}

func (s *TicketService) trackedKeys() []string {
	var keys []string
	for _, r := range tickets.History() {
		keys = append(keys, r.Keys...)
	}
	for k := range tickets.Links() {
		keys = append(keys, k)
	}
	s.mu.Lock()
	for k := range s.opened {
		keys = append(keys, k)
	}
	for _, t := range s.saved.Tickets {
		keys = append(keys, t.Key)
	}
	for _, b := range s.saved.Boards {
		for _, t := range b.Tickets {
			keys = append(keys, t.Key)
		}
	}
	s.mu.Unlock()
	slices.Sort(keys)
	return slices.Compact(keys)
}

// addReviews finds the latest finished review of each branch: one by an agent,
// or the user's own of an agent's changes.
func (s *TicketService) addReviews(progress map[string]*tickets.Progress) {
	if len(progress) == 0 {
		return
	}
	jobs := prreview.Jobs("")
	reviews, _ := review.List(s.terminals.dir)
	for _, p := range progress {
		if p.Branch == "" {
			continue
		}
		mine := func(root string) bool {
			root = filepath.Clean(root)
			return root == filepath.Clean(p.Root) || p.Dir != "" && root == filepath.Clean(p.Dir)
		}
		for _, j := range jobs {
			if j.Verdict != nil && j.Branch == p.Branch && mine(j.Root) && j.Verdict.Submitted.After(p.Reviewed) {
				p.Reviewed = j.Verdict.Submitted
			}
		}
		for _, r := range reviews {
			if r.Kind == review.Code && r.Decision == review.Approved && mine(r.Repo) && r.Decided.After(p.Reviewed) && p.Has(r.Head, r.Decided) {
				p.Reviewed = r.Decided
			}
		}
	}
}

// addPulls looks up the branches' pull requests on GitHub, at most once a
// minute for each project. It returns why that didn't work, if so.
func (s *TicketService) addPulls(progress map[string]*tickets.Progress) string {
	byRoot := map[string][]codereview.PullQuery{}
	query := func(key string, p *tickets.Progress) codereview.PullQuery {
		if p.Branch != "" {
			return codereview.PullQuery{Branch: p.Branch}
		}
		return codereview.PullQuery{Text: key}
	}
	for key, p := range progress {
		if q := query(key, p); !slices.Contains(byRoot[p.Root], q) {
			byRoot[p.Root] = append(byRoot[p.Root], q)
		}
	}
	problem := ""
	checks := map[string]pullCheck{}
	for root, queries := range byRoot {
		owner, name, err := codereview.GitHubRepo(root)
		if err != nil {
			continue
		}
		s.mu.Lock()
		old := s.pulls[root]
		s.mu.Unlock()
		checks[root] = old
		if time.Since(old.at) < pullsStale && !slices.ContainsFunc(queries, func(q codereview.PullQuery) bool { return !old.asked[q] }) {
			continue
		}
		next := pullCheck{at: time.Now(), found: map[codereview.PullQuery]codereview.Pull{}, asked: map[codereview.PullQuery]bool{}}
		for part := range slices.Chunk(queries, pullsAtATime) {
			var found map[codereview.PullQuery]codereview.Pull
			if found, err = findPulls(owner, name, part); err != nil {
				break
			}
			for _, q := range part {
				next.asked[q] = true
			}
			for q, p := range found {
				next.found[q] = p
			}
		}
		if err != nil {
			problem = "Couldn't check pull requests on GitHub: " + err.Error()
			if r := []rune(problem); len(r) > 300 {
				problem = string(r[:300]) + "…"
			}
			continue
		}
		checks[root] = next
	}
	s.mu.Lock()
	s.pulls = checks
	s.mu.Unlock()
	for key, p := range progress {
		if pull, ok := checks[p.Root].found[query(key, p)]; ok {
			p.Pull = &pull
		}
	}
	return problem
}

// LinkBranch picks the branch a ticket is worked on in. An empty branch lets
// Dogumentor find it again.
func (s *TicketService) LinkBranch(key, root, branch string) error {
	if !jira.ValidKey(key) {
		return errors.New("that isn't a ticket number")
	}
	if branch != "" && !slices.Contains(listedRepos(), root) {
		return errors.New("pick a project")
	}
	if err := tickets.SetLink(key, tickets.Link{Root: root, Branch: branch}); err != nil {
		return err
	}
	s.Track()
	return nil
}

// LocalBranches lists a project's branches, to pick a ticket's from. The one
// changed last comes first.
func (s *TicketService) LocalBranches(root string) []string {
	if !slices.Contains(listedRepos(), root) || !codereview.IsRepo(root) {
		return []string{}
	}
	return tickets.LocalBranches(root)
}
