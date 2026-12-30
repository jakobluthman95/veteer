package main

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/jakobluthman95/dogumentor/internal/jira"
)

const maxBoards = 8

// FollowedBoard is a board the user picked, with what's on it now.
type FollowedBoard struct {
	jira.Board
	Site    string        `json:"site"`
	Fields  jira.Fields   `json:"fields"`
	Sprints []jira.Sprint `json:"sprints"`
	Tickets []jira.Ticket `json:"tickets"`
	More    bool          `json:"more"`
	// Error says why the board couldn't be read; the rest is from before.
	Error string `json:"error"`
}

// fieldsFor picks the story point fields for a ticket: those of its project's
// board, else those of the first board that has them.
func fieldsFor(t savedTickets, key string) jira.Fields {
	project, _, _ := strings.Cut(key, "-")
	var first jira.Fields
	for _, b := range t.Boards {
		if b.Site != t.Site {
			continue
		}
		if b.Project == project {
			return b.Fields
		}
		if first == (jira.Fields{}) {
			first = b.Fields
		}
	}
	return first
}

// readBoards reads the site's boards at the same time. One that fails keeps
// what it had.
func (s *TicketService) readBoards(ctx context.Context, site jira.Site, boards []FollowedBoard) ([]FollowedBoard, error) {
	out := slices.Clone(boards)
	var wg sync.WaitGroup
	errs := make([]error, len(out))
	for i := range out {
		if out[i].Site != site.ID {
			continue
		}
		wg.Go(func() {
			b := out[i]
			errs[i] = s.readBoard(ctx, site, &b)
			if b.Error = ""; errs[i] != nil {
				b = out[i]
				b.Error = errs[i].Error()
			}
			out[i] = b
		})
	}
	wg.Wait()
	for _, err := range errs {
		if errors.Is(err, jira.ErrSignedOut) {
			return nil, err
		}
	}
	return out, nil
}

func (s *TicketService) readBoard(ctx context.Context, site jira.Site, b *FollowedBoard) (err error) {
	if b.Sprints, err = s.client.ActiveSprints(ctx, site, b.Board); err != nil {
		return err
	}
	b.Tickets, b.More, err = s.client.OnBoard(ctx, site, b.Board, b.Sprints, b.Fields)
	return err
}

// here gives the site and the board with an ID, if it's followed.
func (s *TicketService) here(board int) (jira.Site, *FollowedBoard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	site := siteOf(s.saved)
	if !s.signedIn || site.ID == "" {
		return site, nil, jira.ErrSignedOut
	}
	for _, b := range s.saved.Boards {
		if b.ID == board && b.Site == site.ID {
			return site, &b, nil
		}
	}
	return site, nil, nil
}

// FindBoards looks for boards to follow, by name or project key.
func (s *TicketService) FindBoards(name string) ([]jira.Board, error) {
	site, _, err := s.here(0)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTime)
	defer cancel()
	list, err := s.client.Boards(ctx, site, name)
	return list, s.ended(err)
}

// FollowBoard adds a board to the Tickets page.
func (s *TicketService) FollowBoard(b jira.Board) error {
	site, known, err := s.here(b.ID)
	if err != nil {
		return err
	}
	if known != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTime)
	defer cancel()
	next := FollowedBoard{Board: b, Site: site.ID, Sprints: []jira.Sprint{}, Tickets: []jira.Ticket{}}
	// Without the fields the board works, but shows no story points.
	next.Fields, _ = s.client.BoardFields(ctx, site, b.ID)
	if err := s.ended(s.readBoard(ctx, site, &next)); err != nil {
		return err
	}
	s.mu.Lock()
	n := 0
	for _, x := range s.saved.Boards {
		if x.Site == site.ID {
			n++
		}
		if x.Site == site.ID && x.ID == b.ID {
			s.mu.Unlock()
			return nil
		}
	}
	if n >= maxBoards {
		s.mu.Unlock()
		return errors.New("you can follow 8 boards. Stop following another one first")
	}
	s.saved.Boards = append(slices.Clone(s.saved.Boards), next)
	s.version++
	err = saveTickets(s.saved)
	s.mu.Unlock()
	s.emit()
	go func() { _ = s.Refresh() }() // your own tickets get their story points now
	return err
}

// UnfollowBoard takes a board off the Tickets page.
func (s *TicketService) UnfollowBoard(id int) error {
	s.mu.Lock()
	s.saved.Boards = slices.DeleteFunc(slices.Clone(s.saved.Boards), func(b FollowedBoard) bool { return b.ID == id && b.Site == s.saved.Site })
	s.version++
	err := saveTickets(s.saved)
	s.mu.Unlock()
	s.emit()
	return err
}

var ticketNumber = regexp.MustCompile(`^(?i)([a-z][a-z0-9_]*-)?[0-9]+$`)

// Backlog reads a page of a followed board's backlog. A ticket number finds
// that ticket, wherever it is.
func (s *TicketService) Backlog(board int, q jira.Search) (*jira.Page, error) {
	site, b, err := s.here(board)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, errors.New("you don't follow that board anymore")
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTime)
	defer cancel()
	if text := strings.TrimSpace(q.Text); ticketNumber.MatchString(text) {
		if !strings.Contains(text, "-") {
			text = b.Project + "-" + text
		}
		if i, err := s.issue(ctx, strings.ToUpper(text)); err == nil {
			return &jira.Page{Tickets: []jira.Ticket{i.Ticket}, Total: 1}, nil
		} else if errors.Is(err, jira.ErrSignedOut) {
			return nil, err
		}
	}
	p, err := s.client.Backlog(ctx, site, b.Board, b.Sprints, q, b.Fields)
	return p, s.ended(err)
}
