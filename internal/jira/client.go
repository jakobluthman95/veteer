package jira

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Site is an Atlassian site the user can open Jira on.
type Site struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// Ticket is a Jira issue, as the list shows it.
type Ticket struct {
	Key         string   `json:"key"`
	Summary     string   `json:"summary"`
	URL         string   `json:"url"`
	Type        string   `json:"type"`
	Priority    string   `json:"priority"`
	Status      string   `json:"status"`
	Category    string   `json:"category"` // "To Do", "In Progress" or "Done"
	Project     string   `json:"project"`
	ProjectName string   `json:"projectName"`
	Labels      []string `json:"labels"`
	Due         string   `json:"due"`
	Parent      *Related `json:"parent"`
	Assignee    string   `json:"assignee"`
	AssigneeID  string   `json:"assigneeId"`
	// Points and Completed are the story points, nil when there are none.
	Points    *float64 `json:"points"`
	Completed *float64 `json:"completed"`
	// Pulls is the state of the pull requests Jira knows about: "open",
	// "merged", "declined" or "". PullCount is how many there are.
	Pulls     string    `json:"pulls"`
	PullCount int       `json:"pullCount"`
	Created   time.Time `json:"created,omitzero"`
	Updated   time.Time `json:"updated,omitzero"`
}

// Related is another ticket, and how it's related in words.
type Related struct {
	Key      string `json:"key"`
	Summary  string `json:"summary"`
	Status   string `json:"status"`
	URL      string `json:"url"`
	Relation string `json:"relation"`
}

// Comment is a comment on a ticket, in Markdown or HTML.
type Comment struct {
	Author  string    `json:"author"`
	Body    string    `json:"body"`
	Created time.Time `json:"created,omitzero"`
}

// Issue is a ticket with everything an agent needs to know about it.
type Issue struct {
	Ticket
	Description string    `json:"description"`
	Reporter    string    `json:"reporter"`
	Links       []Related `json:"links"`
	Comments    []Comment `json:"comments"`
	// CommentCount is how many there are; Comments has the latest ones.
	CommentCount int `json:"commentCount"`
	// CommentsError says why the comments couldn't be read.
	CommentsError string `json:"commentsError"`
}

const (
	pageSize    = 100
	maxTickets  = 300
	maxComments = 50
)

// Client reads from Jira with the login in the keychain.
type Client struct {
	endpoint string
	http     *http.Client
	tokens   *tokens

	mu      sync.Mutex
	session *mcp.ClientSession
}

func New() *Client { return newClient(Endpoint, http.DefaultClient) }

func newClient(endpoint string, c *http.Client) *Client {
	return &Client{endpoint: endpoint, http: c, tokens: &tokens{client: c}}
}

// SignedIn reports whether there's a login. It doesn't ask Atlassian.
func (c *Client) SignedIn() (bool, error) {
	_, err := loadLogin()
	if errors.Is(err, ErrSignedOut) {
		return false, nil
	}
	return err == nil, err
}

// MayWrite reports whether the user let Dogumentor change tickets.
func (c *Client) MayWrite() bool {
	l, err := loadLogin()
	return err == nil && l.Write
}

// SignIn signs in through the browser, which open shows the page in. With
// write, it also asks for access to change tickets.
func (c *Client) SignIn(ctx context.Context, open func(url string) error, write bool) error {
	cb, err := listen()
	if err != nil {
		return err
	}
	defer cb.close()
	h, err := signIn(cb, c.http, open, c.tokens, write)
	if err != nil {
		return err
	}
	c.drop(nil)
	s, err := c.connect(ctx, h)
	if err != nil {
		return err
	}
	return s.Close()
}

// SignOut forgets the login.
func (c *Client) SignOut() error {
	c.drop(nil)
	c.tokens.set(nil)
	return deleteLogin()
}

func (c *Client) connect(ctx context.Context, h auth.OAuthHandler) (*mcp.ClientSession, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "dogumentor", Title: "Dogumentor", Version: "1"}, nil)
	return client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: c.endpoint, HTTPClient: c.http, DisableStandaloneSSE: true, OAuthHandler: h}, nil)
}

func (c *Client) open(ctx context.Context) (*mcp.ClientSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != nil {
		return c.session, nil
	}
	s, err := c.connect(ctx, c.tokens)
	if err != nil {
		return nil, err
	}
	c.session = s
	return s, nil
}

// drop closes the connection, if it's still s; nil closes any.
func (c *Client) drop(s *mcp.ClientSession) {
	c.mu.Lock()
	old := c.session
	if s != nil && old != s {
		old = nil
	} else {
		c.session = nil
	}
	c.mu.Unlock()
	if old != nil {
		go old.Close()
	}
}

// call runs a tool that reads, and decodes its answer into out.
func (c *Client) call(ctx context.Context, tool string, args map[string]any, out any) error {
	return c.run(ctx, tool, args, out, 1)
}

// run calls a tool, and tries again up to retries times when that fails on
// the way. A change isn't tried again, as it may have been made.
func (c *Client) run(ctx context.Context, tool string, args map[string]any, out any, retries int) error {
	var res *mcp.CallToolResult
	for try := 0; ; try++ {
		s, err := c.open(ctx)
		if err == nil {
			if res, err = s.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args}); err == nil {
				break
			}
			c.drop(s)
		}
		if try >= retries || ctx.Err() != nil || errors.Is(err, ErrSignedOut) || errors.Is(err, ErrRefused) {
			return tidy(err)
		}
	}
	text := ""
	for _, part := range res.Content {
		if t, ok := part.(*mcp.TextContent); ok {
			text = t.Text
			break
		}
	}
	if res.IsError {
		return &saidNo{reason(text)}
	}
	raw := []byte(text)
	if res.StructuredContent != nil {
		b, err := json.Marshal(res.StructuredContent)
		if err != nil {
			return err
		}
		raw = b
	}
	var wrapped struct {
		Data json.RawMessage `json:"data"`
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, &wrapped); err != nil {
		return fmt.Errorf("can't read Jira's answer: %w", err)
	}
	if len(wrapped.Data) > 0 {
		raw = wrapped.Data
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("can't read Jira's answer: %w", err)
	}
	return nil
}

// tidy keeps the errors the app knows and shortens the others.
func tidy(err error) error {
	for _, known := range []error{ErrSignedOut, ErrRefused, context.Canceled} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("Jira didn't answer in time")
	}
	return fmt.Errorf("can't reach Jira: %s", shorten(err.Error(), 300))
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// Sites lists the sites where the user has Jira.
func (c *Client) Sites(ctx context.Context) ([]Site, error) {
	var res struct {
		Resources []struct {
			CloudID  string `json:"cloudId"`
			URL      string `json:"url"`
			Products []struct {
				ID string `json:"id"`
			} `json:"products"`
		} `json:"resources"`
	}
	if err := c.call(ctx, "getAccessibleAtlassianResources", map[string]any{}, &res); err != nil {
		return nil, err
	}
	out := []Site{}
	for _, r := range res.Resources {
		jira := len(r.Products) == 0
		for _, p := range r.Products {
			jira = jira || p.ID == "jira"
		}
		if jira && r.CloudID != "" && strings.HasPrefix(r.URL, "https://") {
			out = append(out, Site{ID: r.CloudID, URL: strings.TrimRight(r.URL, "/")})
		}
	}
	return out, nil
}

type named struct {
	Name string `json:"name"`
}

type person struct {
	AccountID   string `json:"accountId"`
	DisplayName string `json:"displayName"`
}

type rawIssue struct {
	Key    string `json:"key"`
	Fields struct {
		Summary     string          `json:"summary"`
		Description json.RawMessage `json:"description"`
		Status      struct {
			Name           string `json:"name"`
			StatusCategory named  `json:"statusCategory"`
		} `json:"status"`
		Priority  named  `json:"priority"`
		IssueType named  `json:"issuetype"`
		Assignee  person `json:"assignee"`
		Reporter  person `json:"reporter"`
		Project   struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		} `json:"project"`
		Labels     []string    `json:"labels"`
		Due        string      `json:"duedate"`
		Created    string      `json:"created"`
		Updated    string      `json:"updated"`
		Parent     *rawIssue   `json:"parent"`
		Subtasks   []*rawIssue `json:"subtasks"`
		IssueLinks []struct {
			Type struct {
				Inward  string `json:"inward"`
				Outward string `json:"outward"`
			} `json:"type"`
			Inward  *rawIssue `json:"inwardIssue"`
			Outward *rawIssue `json:"outwardIssue"`
		} `json:"issuelinks"`
		Custom map[string]struct {
			ID    string          `json:"id"`
			Value json.RawMessage `json:"value"`
		} `json:"customFields"`
	} `json:"fields"`
}

var listFields = []string{"summary", "status", "priority", "issuetype", "created", "updated", "project", "parent", "labels", "duedate", "assignee", developmentField}

// developmentField is where Jira keeps what it knows about pull requests. It
// has the same ID on every site.
const developmentField = "customfield_10000"

// Fields are the IDs of the story point fields, which differ per site. An
// empty one isn't known.
type Fields struct {
	Points    string `json:"points"`
	Completed string `json:"completed"`
}

func (f Fields) list() []string {
	out := slices.Clone(listFields)
	for _, id := range []string{f.Points, f.Completed} {
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

// Mine lists the open tickets assigned to the user, the latest change first.
// more says there are others that aren't in the list.
func (c *Client) Mine(ctx context.Context, site Site, f Fields) (tickets []Ticket, more bool, err error) {
	tickets = []Ticket{}
	next := ""
	for {
		args := map[string]any{"cloudId": site.ID, "jql": "assignee = currentUser() AND statusCategory != Done ORDER BY updated DESC",
			"fields": f.list(), "maxResults": pageSize, "view": "evidence"}
		if next != "" {
			args["nextPageToken"] = next
		}
		var res struct {
			Issues []*rawIssue `json:"issues"`
			Next   string      `json:"nextPageToken"`
			IsLast bool        `json:"isLast"`
		}
		if err := c.call(ctx, "searchJiraIssuesUsingJql", args, &res); err != nil {
			return nil, false, err
		}
		for _, r := range res.Issues {
			if ValidKey(r.Key) {
				tickets = append(tickets, r.ticket(site, f))
			}
		}
		if res.IsLast || res.Next == "" || res.Next == next {
			return tickets, false, nil
		}
		if len(tickets) >= maxTickets {
			return tickets, true, nil
		}
		next = res.Next
	}
}

var keyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)

// ValidKey reports whether key looks like PROJ-123. Keys end up in file and
// branch names, so nothing else is let through.
func ValidKey(key string) bool { return keyPattern.MatchString(key) }

// Issue reads a ticket with its description, links and latest comments.
func (c *Client) Issue(ctx context.Context, site Site, key string, f Fields) (*Issue, error) {
	if !ValidKey(key) {
		return nil, fmt.Errorf("%q isn't a ticket number", key)
	}
	var r rawIssue
	if err := c.call(ctx, "getJiraIssue", map[string]any{"cloudId": site.ID, "issueIdOrKey": key, "view": "evidence", "responseContentFormat": "markdown",
		"fields": append(f.list(), "description", "reporter", "issuelinks", "subtasks")}, &r); err != nil {
		return nil, err
	}
	if !ValidKey(r.Key) {
		return nil, fmt.Errorf("Jira gave no ticket for %s", key)
	}
	out := &Issue{Ticket: r.ticket(site, f), Reporter: r.Fields.Reporter.DisplayName, Links: []Related{}, Comments: []Comment{}}
	_ = json.Unmarshal(r.Fields.Description, &out.Description)
	for _, l := range r.Fields.IssueLinks {
		if l.Inward != nil {
			out.Links = append(out.Links, l.Inward.related(site, l.Type.Inward))
		}
		if l.Outward != nil {
			out.Links = append(out.Links, l.Outward.related(site, l.Type.Outward))
		}
	}
	for _, s := range r.Fields.Subtasks {
		if s != nil {
			out.Links = append(out.Links, s.related(site, "subtask"))
		}
	}
	var cs struct {
		Total    int `json:"total"`
		Comments []struct {
			Author  person `json:"author"`
			Body    string `json:"body"`
			Created string `json:"created"`
		} `json:"comments"`
	}
	if err := c.call(ctx, "listJiraIssueComments", map[string]any{"cloudId": site.ID, "issueIdOrKey": key, "maxResults": maxComments,
		"orderBy": "-created", "responseContentFormat": "markdown"}, &cs); err != nil {
		out.CommentsError = err.Error()
		return out, nil
	}
	out.CommentCount = max(cs.Total, len(cs.Comments))
	for _, x := range cs.Comments {
		out.Comments = append(out.Comments, Comment{Author: x.Author.DisplayName, Body: x.Body, Created: parseTime(x.Created)})
	}
	slices.Reverse(out.Comments)
	return out, nil
}

func (r *rawIssue) ticket(site Site, ids Fields) Ticket {
	f := r.Fields
	t := Ticket{Key: r.Key, Summary: strings.Join(strings.Fields(f.Summary), " "), URL: site.browse(r.Key), Type: f.IssueType.Name, Priority: f.Priority.Name,
		Status: f.Status.Name, Category: f.Status.StatusCategory.Name, Project: f.Project.Key, ProjectName: f.Project.Name, Labels: f.Labels, Due: f.Due,
		Created: parseTime(f.Created), Updated: parseTime(f.Updated), Assignee: f.Assignee.DisplayName, AssigneeID: f.Assignee.AccountID}
	for _, c := range f.Custom {
		switch c.ID {
		case "":
		case developmentField:
			var text string
			_ = json.Unmarshal(c.Value, &text)
			t.Pulls, t.PullCount = pulls(text)
		case ids.Points:
			_ = json.Unmarshal(c.Value, &t.Points)
		case ids.Completed:
			_ = json.Unmarshal(c.Value, &t.Completed)
		}
	}
	if t.Project == "" {
		t.Project, _, _ = strings.Cut(r.Key, "-")
	}
	if t.Labels == nil {
		t.Labels = []string{}
	}
	if f.Parent != nil && f.Parent.Key != "" {
		p := f.Parent.related(site, "parent")
		t.Parent = &p
	}
	return t
}

func (r *rawIssue) related(site Site, how string) Related {
	return Related{Key: r.Key, Summary: r.Fields.Summary, Status: r.Fields.Status.Name, URL: site.browse(r.Key), Relation: how}
}

func (s Site) browse(key string) string { return s.URL + "/browse/" + key }

func parseTime(s string) time.Time {
	for _, layout := range []string{"2006-01-02T15:04-0700", "2006-01-02T15:04:05.000-0700", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
