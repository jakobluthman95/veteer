package jira

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const boardIssue = `{"key":"APP-5","fields":{"summary":"On the board","status":{"name":"To Do","statusCategory":{"name":"To Do"}},"assignee":null,"customFields":{
	"Estimate":{"id":"customfield_7","value":3},"Story points completed":{"id":"customfield_8","value":null},
	"Development":{"id":"customfield_10000","value":"{pullrequest={dataType=pullrequest, state=MERGED, stateCount=2}, json={\"cachedValue\":{}}}"}}}}`

var operations = map[string]string{
	"listJiraBoards":           `{"data":{"isLast":true,"values":[{"id":4,"name":"App board","type":"scrum","location":{"projectKey":"APP","projectName":"The app"}}]}}`,
	"getJiraBoardConfig":       `{"data":{"estimation":{"type":"field","field":{"fieldId":"customfield_7","displayName":"Estimate"}}}}`,
	"listJiraBoardSprints":     `{"data":{"values":[{"id":11,"name":"Sprint 1","endDate":"2027-01-04T15:28:20.000Z"}]}}`,
	"getJiraBoardIssueData":    `{"data":{"isLast":false,"nextPageToken":"more","totalCount":80,"issues":[` + boardIssue + `]}}`,
	"listJiraIssueTransitions": `{"data":{"transitions":[{"id":"21","name":"Start","to":{"name":"In Progress","statusCategory":{"key":"indeterminate"}},"isAvailable":true,"fields":{}},{"id":"31","name":"Finish","to":{"name":"Done","statusCategory":{"key":"done"}},"isAvailable":true,"fields":{"customfield_8":{"name":"Story points completed","required":false}}},{"id":"41","name":"Drop","to":{"name":"Dropped","statusCategory":{"key":"done"}},"fields":{"resolution":{"name":"Resolution","required":true}}},{"id":"51","name":"No","to":{"name":"Hidden"},"isAvailable":false}]}}`,
}

var acme = Site{ID: "c1", URL: "https://acme.atlassian.net"}

func TestBoards(t *testing.T) {
	a, c := signedIn(t)
	boards, err := c.Boards(t.Context(), acme, "app")
	if err != nil || len(boards) != 1 || boards[0] != (Board{ID: 4, Name: "App board", Type: "scrum", Project: "APP", Place: "The app"}) {
		t.Fatalf("boards = %+v, %v", boards, err)
	}
	if a.args["listJiraBoards"]["projectKeyOrId"] != "APP" {
		t.Errorf("a project's key isn't tried: %v", a.args["listJiraBoards"])
	}
	f, err := c.BoardFields(t.Context(), acme, 4)
	if err != nil || f != (Fields{Points: "customfield_7", Completed: "customfield_8"}) {
		t.Fatalf("fields = %+v, %v", f, err)
	}
	sprints, err := c.ActiveSprints(t.Context(), acme, boards[0])
	if err != nil || len(sprints) != 1 || sprints[0].Ends.IsZero() {
		t.Fatalf("sprints = %+v, %v", sprints, err)
	}
	p, err := c.Backlog(t.Context(), acme, boards[0], sprints, Search{}, f)
	if err != nil || p.Total != 80 || p.Next != "more" || len(p.Tickets) != 1 {
		t.Fatalf("backlog = %+v, %v", p, err)
	}
	got := p.Tickets[0]
	if got.Points == nil || *got.Points != 3 || got.Completed != nil || got.Pulls != "merged" || got.PullCount != 2 || got.AssigneeID != "" {
		t.Errorf("ticket = %+v", got)
	}
	if none, more, err := c.OnBoard(t.Context(), acme, boards[0], nil, f); err != nil || more || len(none) != 0 {
		t.Errorf("a board between sprints: %v, %v", none, err)
	}
}

func TestBacklogQuery(t *testing.T) {
	got := backlogQuery([]Sprint{{ID: 1}, {ID: 2}}, Search{Text: `log" OR project = X -- é`, Unassigned: true})
	want := `statusCategory != Done AND (sprint is EMPTY OR sprint not in (1, 2)) AND assignee is EMPTY AND summary ~ "log*" AND summary ~ "OR*" AND summary ~ "project*" AND summary ~ "X*" AND summary ~ "é*"`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestPulls(t *testing.T) {
	for text, want := range map[string]string{
		"{}": "", "": "",
		"{repository={count=3, dataType=repository}, build={count=4}}":                 "",
		"{pullrequest={dataType=pullrequest, state=OPEN, stateCount=1}, json={\"a\"}}": "open",
		"{pullrequest={state=SOMETHING}}":                                              "",
	} {
		if got, _ := pulls(text); got != want {
			t.Errorf("%s: %q", text, got)
		}
	}
}

func TestNothingChangesWithoutAccess(t *testing.T) {
	a, c := signedIn(t)
	three := 3.0
	for name, err := range map[string]error{
		"assign": c.Assign(t.Context(), acme, "APP-1"),
		"label":  c.Label(t.Context(), acme, "APP-1", []string{"new"}, nil),
		"points": c.SetNumber(t.Context(), acme, "APP-1", "customfield_7", &three),
		"move":   c.MoveTo(t.Context(), acme, "APP-1", "21", nil),
	} {
		if !errors.Is(err, ErrReadOnly) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if slices.Contains(a.calls, "editJiraIssue") || slices.Contains(a.calls, "transitionJiraIssue") {
		t.Errorf("called %v", a.calls)
	}
}

func TestChanges(t *testing.T) {
	a := fake(t)
	c := newClient(a.URL+"/mcp", a.Client())
	if err := c.SignIn(t.Context(), a.browser(t, "code=the-code"), true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.drop(nil) })
	if !strings.Contains(a.scope, writeScope) || !c.MayWrite() {
		t.Fatalf("scope = %q", a.scope)
	}
	a.set(func() { a.access = "ended" })
	if _, err := c.Sites(t.Context()); err != nil || !c.MayWrite() {
		t.Fatalf("a renewed login lost its access: %v", err)
	}

	edited := func() map[string]any { return a.args["editJiraIssue"] }
	if err := c.Assign(t.Context(), acme, "APP-1"); err != nil || !reflect.DeepEqual(edited()["assignee"], map[string]any{"id": "me"}) {
		t.Fatalf("assign: %v, %v", edited(), err)
	}
	a.set(func() { a.assignee = `{"accountId":"kim","displayName":"Kim"}` })
	if err := c.Assign(t.Context(), acme, "APP-1"); err == nil || !strings.Contains(err.Error(), "Kim has APP-1") {
		t.Errorf("took Kim's ticket: %v", err)
	}
	if err := c.Unassign(t.Context(), acme, "APP-1"); err == nil {
		t.Error("took Kim off")
	}

	a.set(func() { a.labels = `["web","theirs"]` })
	if err := c.Label(t.Context(), acme, "APP-1", []string{"mine"}, []string{"web"}); err != nil {
		t.Fatal(err)
	}
	if got := edited()["fields"]; !reflect.DeepEqual(got, []any{map[string]any{"id": "labels", "value": []any{"theirs", "mine"}}}) {
		t.Errorf("labels = %v", got)
	}
	if err := c.Label(t.Context(), acme, "APP-1", []string{"two words"}, nil); err == nil {
		t.Error("took a label with a space")
	}

	five := 5.0
	if err := c.SetNumber(t.Context(), acme, "APP-1", "customfield_7", &five); err != nil || !reflect.DeepEqual(edited()["fields"], []any{map[string]any{"id": "customfield_7", "value": 5.0}}) {
		t.Errorf("points: %v, %v", edited(), err)
	}
	if err := c.SetNumber(t.Context(), acme, "APP-1", "summary", &five); err == nil {
		t.Error("set another field")
	}

	moves, _, err := c.Moves(t.Context(), acme, "APP-1")
	if err != nil || len(moves) != 3 || moves[0].Category != "In Progress" || !moves[1].AsksCompleted || moves[2].Needs != "Resolution" {
		t.Fatalf("moves = %+v, %v", moves, err)
	}
	if err := c.MoveTo(t.Context(), acme, "APP-1", "31", &five); err != nil {
		t.Fatal(err)
	}
	moved := a.args["transitionJiraIssue"]
	if !reflect.DeepEqual(moved["transition"], map[string]any{"id": "31"}) || !reflect.DeepEqual(moved["fields"], []any{map[string]any{"id": "customfield_8", "value": 5.0}}) {
		t.Errorf("moved = %v", moved)
	}
	if err := c.MoveTo(t.Context(), acme, "APP-1", "21", &five); err != nil || a.args["transitionJiraIssue"]["fields"] != nil {
		t.Errorf("sent points along that weren't asked for: %v, %v", a.args["transitionJiraIssue"], err)
	}
	for _, id := range []string{"41", "51", "99"} {
		if err := c.MoveTo(t.Context(), acme, "APP-1", id, nil); err == nil {
			t.Errorf("moved with %s", id)
		}
	}
}
