package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/jira"
)

// stubJira is a Jira with one ticket, which is on one board.
type stubJira struct {
	ticketSource
	mu      sync.Mutex
	ticket  jira.Ticket
	write   bool
	changes int
	broken  error
}

func (j *stubJira) SignedIn() (bool, error) { return true, nil }
func (j *stubJira) MayWrite() bool          { return j.write }
func (j *stubJira) SignIn(_ context.Context, _ func(string) error, write bool) error {
	j.write = write
	return nil
}
func (j *stubJira) Sites(context.Context) ([]jira.Site, error) {
	return []jira.Site{{ID: "s", URL: "https://example.atlassian.net"}}, nil
}
func (j *stubJira) Mine(context.Context, jira.Site, jira.Fields) ([]jira.Ticket, bool, error) {
	return []jira.Ticket{}, false, nil
}
func (j *stubJira) Issue(context.Context, jira.Site, string, jira.Fields) (*jira.Issue, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return &jira.Issue{Ticket: j.ticket}, nil
}
func (j *stubJira) BoardFields(context.Context, jira.Site, int) (jira.Fields, error) {
	return jira.Fields{Points: "p", Completed: "c"}, nil
}
func (j *stubJira) ActiveSprints(context.Context, jira.Site, jira.Board) ([]jira.Sprint, error) {
	return []jira.Sprint{{ID: 1, Name: "Sprint 1"}}, nil
}
func (j *stubJira) OnBoard(context.Context, jira.Site, jira.Board, []jira.Sprint, jira.Fields) ([]jira.Ticket, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return []jira.Ticket{j.ticket}, false, j.broken
}
func (j *stubJira) Assign(context.Context, jira.Site, string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.changes++
	j.ticket.Assignee, j.ticket.AssigneeID = "Kim", "kim"
	return nil
}

func TestTicketChanges(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	site := jira.Site{ID: "s", URL: "https://example.atlassian.net"}
	src := &stubJira{ticket: jira.Ticket{Key: "APP-1", Project: "APP"}}
	s := &TicketService{client: src, signedIn: true}
	s.saved.Site, s.saved.Sites = site.ID, []jira.Site{site}
	if err := s.FollowBoard(jira.Board{ID: 7, Name: "App", Type: "scrum", Project: "APP"}); err != nil {
		t.Fatal(err)
	}

	if err := s.AssignMe("APP-1"); !errors.Is(err, jira.ErrReadOnly) || src.changes != 0 {
		t.Fatalf("a read-only login: %v, %d changes", err, src.changes)
	}
	if err := s.signIn(true); err != nil {
		t.Fatal(err)
	}
	if st := s.State(); !st.MayWrite || len(st.Boards) != 1 {
		t.Fatalf("after allowing changes: %+v", st)
	}
	if err := s.AssignMe("APP-1"); err != nil {
		t.Fatal(err)
	}
	if b := s.State().Boards[0]; b.Tickets[0].AssigneeID != "kim" || b.Fields.Points != "p" {
		t.Fatalf("the board wasn't updated: %+v", b)
	}

	src.mu.Lock()
	src.broken = errors.New("no answer")
	src.mu.Unlock()
	for end := time.Now().Add(5 * time.Second); s.State().Boards[0].Error == ""; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a board that can't be read has no error")
		}
		_ = s.Refresh()
	}
	if b := s.State().Boards[0]; len(b.Tickets) != 1 {
		t.Fatalf("a board that can't be read lost its tickets: %+v", b)
	}
	for s.State().Checking {
		time.Sleep(time.Millisecond)
	}
}
