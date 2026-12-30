package jira

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Board is a Jira board.
type Board struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"` // "scrum", "kanban" or "simple"
	Project string `json:"project"`
	// Place is the project's name.
	Place string `json:"place"`
}

// Sprint is a board's active sprint.
type Sprint struct {
	ID   int       `json:"id"`
	Name string    `json:"name"`
	Goal string    `json:"goal"`
	Ends time.Time `json:"ends,omitzero"`
}

// Search narrows a backlog down.
type Search struct {
	Text       string `json:"text"`
	Unassigned bool   `json:"unassigned"`
	// From is where the next page starts, from the page before.
	From string `json:"from"`
}

// Page is a part of a backlog.
type Page struct {
	Tickets []Ticket `json:"tickets"`
	Next    string   `json:"next"`
	// Total is how many there are, on the first page.
	Total int `json:"total"`
}

// read runs one of the operations that the server doesn't list as tools.
func (c *Client) read(ctx context.Context, site Site, name string, inputs map[string]any, out any) error {
	return c.call(ctx, "executeRead", map[string]any{"name": name, "cloudId": site.ID, "inputs": inputs, "view": "evidence"}, out)
}

// Boards finds boards by name. Without one, it lists the first ones.
func (c *Client) Boards(ctx context.Context, site Site, name string) ([]Board, error) {
	inputs := map[string]any{"maxResults": 50, "orderBy": "name"}
	if name = strings.TrimSpace(name); name != "" {
		inputs["name"] = name
	}
	type page struct {
		Values []struct {
			ID       int    `json:"id"`
			Name     string `json:"name"`
			Type     string `json:"type"`
			Location struct {
				ProjectKey  string `json:"projectKey"`
				ProjectName string `json:"projectName"`
			} `json:"location"`
		} `json:"values"`
	}
	find := func(inputs map[string]any, out []Board) ([]Board, error) {
		var res page
		if err := c.call(ctx, "executeRead", map[string]any{"name": "listJiraBoards", "cloudId": site.ID, "inputs": inputs}, &res); err != nil {
			return nil, err
		}
		for _, b := range res.Values {
			if b.ID > 0 && b.Name != "" && !slices.ContainsFunc(out, func(x Board) bool { return x.ID == b.ID }) {
				out = append(out, Board{ID: b.ID, Name: b.Name, Type: b.Type, Project: b.Location.ProjectKey, Place: b.Location.ProjectName})
			}
		}
		return out, nil
	}
	out, err := find(inputs, []Board{})
	if err != nil {
		return nil, err
	}
	// A project's key finds its boards too, whatever they're called.
	if key := strings.ToUpper(name); projectPattern.MatchString(key) {
		if more, err := find(map[string]any{"maxResults": 50, "projectKeyOrId": key}, out); err == nil {
			out = more
		}
	}
	return out, nil
}

var projectPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`)

var completedName = regexp.MustCompile(`(?i)(points?\s+(completed|done|burned)|(completed|done)\s+(story\s+)?points?)`)

// BoardFields finds the story point fields a board uses. The points are part
// of its settings; the completed ones are known by the name of the field.
func (c *Client) BoardFields(ctx context.Context, site Site, board int) (Fields, error) {
	var f Fields
	var config struct {
		Estimation struct {
			Type  string `json:"type"`
			Field struct {
				ID string `json:"fieldId"`
			} `json:"field"`
		} `json:"estimation"`
	}
	if err := c.call(ctx, "executeRead", map[string]any{"name": "getJiraBoardConfig", "cloudId": site.ID, "inputs": map[string]any{"boardId": board}}, &config); err != nil {
		return f, err
	}
	// Boards can also estimate in hours, which isn't a custom field.
	if strings.HasPrefix(config.Estimation.Field.ID, "customfield_") {
		f.Points = config.Estimation.Field.ID
	}
	var res struct {
		Issues []*rawIssue `json:"issues"`
	}
	err := c.read(ctx, site, "getJiraBoardIssueData", map[string]any{"boardId": board, "dataset": "all", "maxResults": 25}, &res)
	for _, i := range res.Issues {
		for name, x := range i.Fields.Custom {
			if completedName.MatchString(name) && strings.HasPrefix(x.ID, "customfield_") {
				f.Completed = x.ID
			}
		}
	}
	return f, err
}

// ActiveSprints lists the sprints going on. A board without sprints has none.
func (c *Client) ActiveSprints(ctx context.Context, site Site, b Board) ([]Sprint, error) {
	out := []Sprint{}
	if b.Type == "kanban" {
		return out, nil
	}
	var res struct {
		Values []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Goal string `json:"goal"`
			End  string `json:"endDate"`
		} `json:"values"`
	}
	err := c.call(ctx, "executeRead", map[string]any{"name": "listJiraBoardSprints", "cloudId": site.ID, "inputs": map[string]any{"boardId": b.ID, "state": "active"}}, &res)
	if err != nil {
		var said *saidNo
		if b.Type == "simple" && errors.As(err, &said) {
			return out, nil // it's a board that has sprints turned off
		}
		return nil, err
	}
	for _, v := range res.Values {
		out = append(out, Sprint{ID: v.ID, Name: v.Name, Goal: v.Goal, Ends: parseTime(v.End)})
	}
	return out, nil
}

func sprintIDs(sprints []Sprint) string {
	ids := make([]string, len(sprints))
	for i, s := range sprints {
		ids[i] = strconv.Itoa(s.ID)
	}
	return strings.Join(ids, ", ")
}

// OnBoard lists what's on a board now: the tickets in its active sprints, done
// ones too, or everything that isn't done on a board without sprints.
func (c *Client) OnBoard(ctx context.Context, site Site, b Board, sprints []Sprint, f Fields) (tickets []Ticket, more bool, err error) {
	tickets = []Ticket{}
	jql := "statusCategory != Done"
	if len(sprints) > 0 {
		jql = "sprint in (" + sprintIDs(sprints) + ")"
	} else if b.Type == "scrum" {
		return tickets, false, nil
	}
	next := ""
	for {
		p, err := c.boardPage(ctx, site, b.ID, "board", jql, next, pageSize, false, f)
		if err != nil {
			return nil, false, err
		}
		tickets = append(tickets, p.Tickets...)
		if p.Next == "" || p.Next == next {
			return tickets, false, nil
		}
		if len(tickets) >= maxTickets {
			return tickets, true, nil
		}
		next = p.Next
	}
}

// Backlog reads a page of the open tickets that aren't in an active sprint, in
// the order of the board.
func (c *Client) Backlog(ctx context.Context, site Site, b Board, sprints []Sprint, q Search, f Fields) (*Page, error) {
	return c.boardPage(ctx, site, b.ID, "all", backlogQuery(sprints, q), q.From, backlogPage, q.From == "", f)
}

const backlogPage = 100

func backlogQuery(sprints []Sprint, q Search) string {
	jql := "statusCategory != Done"
	if len(sprints) > 0 {
		jql += " AND (sprint is EMPTY OR sprint not in (" + sprintIDs(sprints) + "))"
	}
	if q.Unassigned {
		jql += " AND assignee is EMPTY"
	}
	// Only letters and digits go in, so nothing the user types can be a part
	// of the query itself.
	for _, w := range strings.FieldsFunc(q.Text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		jql += ` AND summary ~ "` + w + `*"`
	}
	return jql
}

func (c *Client) boardPage(ctx context.Context, site Site, board int, dataset, jql, from string, size int, count bool, f Fields) (*Page, error) {
	inputs := map[string]any{"boardId": board, "dataset": dataset, "jql": jql, "maxResults": size, "fields": f.list()}
	if count {
		inputs["searchResultMode"] = "all"
	}
	if from != "" {
		inputs["nextPageToken"] = from
	}
	var res struct {
		Issues []*rawIssue `json:"issues"`
		Next   string      `json:"nextPageToken"`
		IsLast bool        `json:"isLast"`
		Total  int         `json:"totalCount"`
	}
	if err := c.read(ctx, site, "getJiraBoardIssueData", inputs, &res); err != nil {
		return nil, err
	}
	out := &Page{Tickets: []Ticket{}, Total: res.Total}
	for _, r := range res.Issues {
		if ValidKey(r.Key) {
			out.Tickets = append(out.Tickets, r.ticket(site, f))
		}
	}
	if !res.IsLast {
		out.Next = res.Next
	}
	return out, nil
}

var pullState = regexp.MustCompile(`pullrequest=\{([^{}]*)\}`)

// pulls reads the state of the pull requests out of Jira's development field,
// which is text such as {pullrequest={state=OPEN, stateCount=1}, json={…}}.
func pulls(text string) (state string, count int) {
	m := pullState.FindStringSubmatch(text)
	if m == nil {
		return "", 0
	}
	for part := range strings.SplitSeq(m[1], ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "state":
			state = strings.ToLower(v)
		case "stateCount":
			count, _ = strconv.Atoi(v)
		}
	}
	if !slices.Contains([]string{"open", "merged", "declined"}, state) {
		return "", 0
	}
	return state, count
}

// saidNo is a refusal in Jira's own words.
type saidNo struct{ text string }

func (e *saidNo) Error() string { return "Jira says: " + e.text }

// reason takes the message out of an error that Jira gives as JSON.
func reason(text string) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(text), &e) == nil && e.Message != "" {
		text = e.Message
	}
	if text = strings.TrimSpace(text); text == "" {
		return "no reason given"
	}
	return shorten(text, 300)
}
