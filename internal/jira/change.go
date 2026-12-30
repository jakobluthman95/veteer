package jira

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Move is a status a ticket can be moved to.
type Move struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Category string `json:"category"`
	// AsksCompleted: Jira asks for the completed story points with it.
	AsksCompleted bool `json:"asksCompleted"`
	// Needs names a field that Jira demands and Dogumentor can't fill in.
	Needs string `json:"needs"`
}

var categories = map[string]string{"new": "To Do", "indeterminate": "In Progress", "done": "Done"}

// Moves lists the statuses the user can move a ticket to, and the field for
// the completed story points if a move asks for that.
func (c *Client) Moves(ctx context.Context, site Site, key string) (moves []Move, completed string, err error) {
	if !ValidKey(key) {
		return nil, "", fmt.Errorf("%q isn't a ticket number", key)
	}
	var res struct {
		Transitions []struct {
			ID string `json:"id"`
			To struct {
				Name     string `json:"name"`
				Category struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"to"`
			Available *bool `json:"isAvailable"`
			Fields    map[string]struct {
				Name       string `json:"name"`
				Required   bool   `json:"required"`
				HasDefault bool   `json:"hasDefaultValue"`
			} `json:"fields"`
		} `json:"transitions"`
	}
	if err := c.call(ctx, "executeRead", map[string]any{"name": "listJiraIssueTransitions", "cloudId": site.ID,
		"inputs": map[string]any{"issueIdOrKey": key, "expand": "transitions.fields"}}, &res); err != nil {
		return nil, "", err
	}
	moves = []Move{}
	for _, t := range res.Transitions {
		if t.ID == "" || t.To.Name == "" || t.Available != nil && !*t.Available {
			continue
		}
		m := Move{ID: t.ID, Status: t.To.Name, Category: categories[t.To.Category.Key]}
		for id, f := range t.Fields {
			switch {
			case completedName.MatchString(f.Name) && strings.HasPrefix(id, "customfield_"):
				m.AsksCompleted, completed = true, id
			case f.Required && !f.HasDefault:
				m.Needs = f.Name
			}
		}
		moves = append(moves, m)
	}
	return moves, completed, nil
}

// change runs one of the two tools that change a ticket.
func (c *Client) change(ctx context.Context, tool string, args map[string]any) error {
	if !c.MayWrite() {
		return ErrReadOnly
	}
	return c.run(ctx, tool, args, nil, 0)
}

func (c *Client) edit(ctx context.Context, site Site, key string, fields ...map[string]any) error {
	if !ValidKey(key) {
		return fmt.Errorf("%q isn't a ticket number", key)
	}
	return c.change(ctx, "editJiraIssue", map[string]any{"cloudId": site.ID, "issueIdOrKey": key, "fields": fields})
}

// now reads the parts of a ticket that a change depends on.
func (c *Client) now(ctx context.Context, site Site, key string) (Ticket, error) {
	if !ValidKey(key) {
		return Ticket{}, fmt.Errorf("%q isn't a ticket number", key)
	}
	var r rawIssue
	if err := c.call(ctx, "getJiraIssue", map[string]any{"cloudId": site.ID, "issueIdOrKey": key, "view": "evidence", "fields": []string{"assignee", "labels", "status"}}, &r); err != nil {
		return Ticket{}, err
	}
	if r.Key != key {
		return Ticket{}, fmt.Errorf("%s is %s now. Open that one instead", key, r.Key)
	}
	return r.ticket(site, Fields{}), nil
}

// Me is the user's account ID.
func (c *Client) Me(ctx context.Context) (string, error) {
	var res struct {
		AccountID string `json:"accountId"`
	}
	if err := c.call(ctx, "atlassianUserInfo", map[string]any{}, &res); err != nil {
		return "", err
	}
	if res.AccountID == "" {
		return "", errors.New("Atlassian didn't say who you are")
	}
	return res.AccountID, nil
}

// Assign gives the user a ticket that nobody has.
func (c *Client) Assign(ctx context.Context, site Site, key string) error {
	me, err := c.Me(ctx)
	if err != nil {
		return err
	}
	t, err := c.now(ctx, site, key)
	if err != nil {
		return err
	}
	switch t.AssigneeID {
	case me:
		return nil
	case "":
		return c.change(ctx, "editJiraIssue", map[string]any{"cloudId": site.ID, "issueIdOrKey": key, "assignee": map[string]any{"id": me}})
	}
	return fmt.Errorf("%s has %s already", t.Assignee, key)
}

// Unassign takes the user off a ticket. It leaves someone else's alone.
func (c *Client) Unassign(ctx context.Context, site Site, key string) error {
	me, err := c.Me(ctx)
	if err != nil {
		return err
	}
	t, err := c.now(ctx, site, key)
	if err != nil {
		return err
	}
	switch t.AssigneeID {
	case "":
		return nil
	case me:
		return c.edit(ctx, site, key, map[string]any{"name": "Assignee", "value": nil})
	}
	return fmt.Errorf("%s has %s now", t.Assignee, key)
}

// Label adds and removes labels. Jira replaces the whole list, so it's read
// first, to keep what others added meanwhile.
func (c *Client) Label(ctx context.Context, site Site, key string, add, remove []string) error {
	for i, l := range add {
		if add[i] = strings.TrimSpace(l); add[i] == "" || strings.ContainsAny(add[i], " \t\n") || len(add[i]) > 255 {
			return errors.New("a label is one word, without spaces")
		}
	}
	t, err := c.now(ctx, site, key)
	if err != nil {
		return err
	}
	next := slices.DeleteFunc(slices.Clone(t.Labels), func(l string) bool { return slices.Contains(remove, l) })
	for _, l := range add {
		if !slices.Contains(next, l) {
			next = append(next, l)
		}
	}
	if slices.Equal(next, t.Labels) {
		return nil
	}
	return c.edit(ctx, site, key, map[string]any{"id": "labels", "value": next})
}

// SetNumber sets a story point field, or clears it with nil.
func (c *Client) SetNumber(ctx context.Context, site Site, key, field string, value *float64) error {
	if !strings.HasPrefix(field, "customfield_") {
		return errors.New("Dogumentor doesn't know this field in your Jira yet. Follow the ticket's board first")
	}
	if value != nil && (*value < 0 || *value > 1000) {
		return errors.New("story points go from 0 to 1000")
	}
	var v any
	if value != nil {
		v = *value
	}
	return c.edit(ctx, site, key, map[string]any{"id": field, "value": v})
}

// MoveTo moves a ticket with one of its Moves. completed is only sent along
// when the move asks for it.
func (c *Client) MoveTo(ctx context.Context, site Site, key, move string, completed *float64) error {
	moves, field, err := c.Moves(ctx, site, key)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(moves, func(m Move) bool { return m.ID == move })
	if i < 0 {
		return fmt.Errorf("%s can't be moved there anymore", key)
	}
	if moves[i].Needs != "" {
		return fmt.Errorf("Jira asks for %q with that. Move the ticket in Jira", moves[i].Needs)
	}
	args := map[string]any{"cloudId": site.ID, "issueIdOrKey": key, "transition": map[string]any{"id": move}}
	if moves[i].AsksCompleted && completed != nil {
		if *completed < 0 || *completed > 1000 {
			return errors.New("story points go from 0 to 1000")
		}
		args["fields"] = []map[string]any{{"id": field, "value": *completed}}
	}
	return c.change(ctx, "transitionJiraIssue", args)
}
