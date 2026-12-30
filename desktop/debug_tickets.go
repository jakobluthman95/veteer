//go:build dgmdebug

package main

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/jira"
)

// DGM_SAMPLE_TICKETS names a JSON file with a list of issues to show instead
// of Jira's, to work on the Tickets page without a login. Changes stay in
// memory. DGM_SAMPLE_PULLS names one with pull requests by branch.
func init() {
	sampleTickets = func() ticketSource {
		file := os.Getenv("DGM_SAMPLE_TICKETS")
		if file == "" {
			return nil
		}
		if pulls := os.Getenv("DGM_SAMPLE_PULLS"); pulls != "" {
			findPulls = func(_, _ string, queries []codereview.PullQuery) (map[codereview.PullQuery]codereview.Pull, error) {
				byBranch, out := map[string]codereview.Pull{}, map[codereview.PullQuery]codereview.Pull{}
				b, err := os.ReadFile(pulls)
				if err != nil {
					return nil, err
				}
				err = json.Unmarshal(b, &byBranch)
				for _, q := range queries {
					if p, ok := byBranch[q.Branch+q.Text]; ok {
						out[q] = p
					}
				}
				return out, err
			}
		}
		return &samples{file: file}
	}
}

type samples struct {
	file  string
	in    bool
	write bool
	list  []*jira.Issue
}

func (s *samples) read() ([]*jira.Issue, error) {
	if s.list != nil {
		return s.list, nil
	}
	b, err := os.ReadFile(s.file)
	if err != nil {
		return nil, err
	}
	return s.list, json.Unmarshal(b, &s.list)
}

func (s *samples) where(keep func(*jira.Issue) bool) ([]jira.Ticket, error) {
	list, err := s.read()
	out := []jira.Ticket{}
	for _, i := range list {
		if keep(i) {
			out = append(out, i.Ticket)
		}
	}
	return out, err
}

func (s *samples) SignedIn() (bool, error) { return s.in, nil }

func (s *samples) MayWrite() bool { return s.write }

func (s *samples) SignIn(_ context.Context, _ func(string) error, write bool) error {
	s.in, s.write = true, write
	return nil
}

func (s *samples) SignOut() error { s.in, s.write = false, false; return nil }

func (s *samples) Sites(context.Context) ([]jira.Site, error) {
	return []jira.Site{{ID: "sample", URL: "https://example.atlassian.net"}}, nil
}

func (s *samples) Mine(context.Context, jira.Site, jira.Fields) ([]jira.Ticket, bool, error) {
	list, err := s.where(func(i *jira.Issue) bool { return i.AssigneeID == "me" && i.Category != "Done" })
	return list, false, err
}

func (s *samples) Issue(_ context.Context, _ jira.Site, key string, _ jira.Fields) (*jira.Issue, error) {
	list, err := s.read()
	for _, i := range list {
		if i.Key == key {
			c := *i
			return &c, err
		}
	}
	if err == nil {
		err = os.ErrNotExist
	}
	return nil, err
}

func (s *samples) Boards(context.Context, jira.Site, string) ([]jira.Board, error) {
	return []jira.Board{{ID: 1, Name: "App board", Type: "scrum", Project: "APP", Place: "The app"}, {ID: 2, Name: "Operations", Type: "kanban", Project: "OPS", Place: "Operations"}}, nil
}

func (s *samples) BoardFields(context.Context, jira.Site, int) (jira.Fields, error) {
	return jira.Fields{Points: "customfield_1", Completed: "customfield_2"}, nil
}

func (s *samples) ActiveSprints(_ context.Context, _ jira.Site, b jira.Board) ([]jira.Sprint, error) {
	if b.Type == "kanban" {
		return []jira.Sprint{}, nil
	}
	return []jira.Sprint{{ID: 1, Name: "Sprint 12", Goal: "A menu that works everywhere", Ends: time.Now().Add(6 * 24 * time.Hour)}}, nil
}

const sampleBacklog = "backlog"

func (s *samples) OnBoard(_ context.Context, _ jira.Site, b jira.Board, _ []jira.Sprint, _ jira.Fields) ([]jira.Ticket, bool, error) {
	list, err := s.where(func(i *jira.Issue) bool { return i.Project == b.Project && i.ProjectName != sampleBacklog })
	return list, false, err
}

func (s *samples) Backlog(_ context.Context, _ jira.Site, b jira.Board, _ []jira.Sprint, q jira.Search, _ jira.Fields) (*jira.Page, error) {
	list, err := s.where(func(i *jira.Issue) bool {
		return i.Project == b.Project && i.ProjectName == sampleBacklog && (!q.Unassigned || i.AssigneeID == "") && strings.Contains(strings.ToLower(i.Summary), strings.ToLower(q.Text))
	})
	const size = 5
	from, _ := strconv.Atoi(q.From)
	from = min(from, len(list))
	out := &jira.Page{Tickets: list[from:min(from+size, len(list))], Total: len(list)}
	if from+size < len(list) {
		out.Next = strconv.Itoa(from + size)
	}
	return out, err
}

func (s *samples) edit(key string, fn func(*jira.Issue)) error {
	list, err := s.read()
	for _, i := range list {
		if i.Key == key {
			fn(i)
		}
	}
	return err
}

func (s *samples) Assign(_ context.Context, _ jira.Site, key string) error {
	return s.edit(key, func(i *jira.Issue) { i.Assignee, i.AssigneeID = "Alex Lind", "me" })
}

func (s *samples) Unassign(_ context.Context, _ jira.Site, key string) error {
	return s.edit(key, func(i *jira.Issue) { i.Assignee, i.AssigneeID = "", "" })
}

func (s *samples) Label(_ context.Context, _ jira.Site, key string, add, remove []string) error {
	return s.edit(key, func(i *jira.Issue) {
		i.Labels = append(slices.DeleteFunc(slices.Clone(i.Labels), func(l string) bool { return slices.Contains(remove, l) }), add...)
	})
}

func (s *samples) SetNumber(_ context.Context, _ jira.Site, key, field string, value *float64) error {
	return s.edit(key, func(i *jira.Issue) {
		if field == "customfield_2" {
			i.Completed = value
		} else {
			i.Points = value
		}
	})
}

var sampleMoves = []jira.Move{{ID: "1", Status: "To Do", Category: "To Do"}, {ID: "2", Status: "In Progress", Category: "In Progress"}, {ID: "3", Status: "In Review", Category: "In Progress"},
	{ID: "4", Status: "Done", Category: "Done", AsksCompleted: true}, {ID: "5", Status: "Dropped", Category: "Done", Needs: "Resolution"}}

func (s *samples) Moves(context.Context, jira.Site, string) ([]jira.Move, string, error) {
	return sampleMoves, "customfield_2", nil
}

func (s *samples) MoveTo(_ context.Context, _ jira.Site, key, move string, completed *float64) error {
	return s.edit(key, func(i *jira.Issue) {
		for _, m := range sampleMoves {
			if m.ID == move {
				i.Status, i.Category = m.Status, m.Category
			}
		}
		if completed != nil {
			i.Completed = completed
		}
	})
}
