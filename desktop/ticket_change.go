package main

import (
	"context"
	"errors"
	"slices"

	"github.com/jakobluthman95/dogumentor/internal/jira"
)

// change makes one change to a ticket and shows the ticket as Jira has it then.
func (s *TicketService) change(key string, fn func(ctx context.Context, site jira.Site, f jira.Fields) error) error {
	s.mu.Lock()
	site, f, in, may := siteOf(s.saved), fieldsFor(s.saved, key), s.signedIn, s.mayWrite
	s.mu.Unlock()
	if !in || site.ID == "" {
		return jira.ErrSignedOut
	}
	if !may {
		return jira.ErrReadOnly
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTime)
	defer cancel()
	if err := s.ended(fn(ctx, site, f)); err != nil {
		return err
	}
	if i, err := s.issue(ctx, key); err == nil {
		s.replace(i.Ticket)
	}
	s.emit()
	go func() { _ = s.Refresh() }()
	return nil
}

// replace updates a ticket everywhere it's listed.
func (s *TicketService) replace(t jira.Ticket) {
	in := func(list []jira.Ticket) []jira.Ticket {
		list = slices.Clone(list)
		for i := range list {
			if list[i].Key == t.Key {
				list[i] = t
			}
		}
		return list
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.version++
	s.saved.Tickets = in(s.saved.Tickets)
	s.saved.Boards = slices.Clone(s.saved.Boards)
	for i := range s.saved.Boards {
		s.saved.Boards[i].Tickets = in(s.saved.Boards[i].Tickets)
	}
}

// AssignMe gives the user a ticket that nobody has.
func (s *TicketService) AssignMe(key string) error {
	return s.change(key, func(ctx context.Context, site jira.Site, _ jira.Fields) error { return s.client.Assign(ctx, site, key) })
}

// UnassignMe takes the user off a ticket.
func (s *TicketService) UnassignMe(key string) error {
	return s.change(key, func(ctx context.Context, site jira.Site, _ jira.Fields) error {
		return s.client.Unassign(ctx, site, key)
	})
}

// SetLabels adds and removes labels, and leaves the other ones.
func (s *TicketService) SetLabels(key string, add, remove []string) error {
	return s.change(key, func(ctx context.Context, site jira.Site, _ jira.Fields) error {
		return s.client.Label(ctx, site, key, add, remove)
	})
}

// SetPoints sets the story points, or the completed ones; nil clears them.
func (s *TicketService) SetPoints(key string, completed bool, value *float64) error {
	return s.change(key, func(ctx context.Context, site jira.Site, f jira.Fields) error {
		field := f.Points
		if completed {
			field = f.Completed
		}
		return s.client.SetNumber(ctx, site, key, field, value)
	})
}

// Moves lists the statuses a ticket can go to.
func (s *TicketService) Moves(key string) ([]jira.Move, error) {
	site, _, err := s.here(0)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTime)
	defer cancel()
	moves, _, err := s.client.Moves(ctx, site, key)
	return moves, s.ended(err)
}

// MoveTo changes a ticket's status with one of its Moves.
func (s *TicketService) MoveTo(key, move string, completed *float64) error {
	if move == "" {
		return errors.New("pick a status")
	}
	return s.change(key, func(ctx context.Context, site jira.Site, _ jira.Fields) error {
		return s.client.MoveTo(ctx, site, key, move, completed)
	})
}
