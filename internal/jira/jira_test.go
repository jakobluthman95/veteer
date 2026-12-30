package jira

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/zalando/go-keyring"
)

// atlassian is a stand-in for Atlassian's sign-in and MCP server.
type atlassian struct {
	*httptest.Server
	mu       sync.Mutex
	access   string
	refresh  string
	renewals int
	scope    string
	deny     bool
	calls    []string
	jql      string
	args     map[string]map[string]any // the last arguments of each tool or operation
	labels   string
	assignee string
}

func (a *atlassian) set(fn func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	fn()
}

func fake(t *testing.T) *atlassian {
	t.Helper()
	keyring.MockInit()
	a := &atlassian{args: map[string]map[string]any{}, labels: `["web"]`, assignee: "null"}
	mux := http.NewServeMux()
	a.Server = httptest.NewServer(mux)
	t.Cleanup(a.Close)
	reply := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, 200, map[string]any{"resource": a.URL + "/mcp", "authorization_servers": []string{a.URL},
			"scopes_supported": []string{"read:me", "write:jira:agent-interface", "read:jira:agent-interface", "search:jira:agent-interface", "offline_access"}})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, 200, map[string]any{"issuer": a.URL, "authorization_endpoint": a.URL + "/authorize", "token_endpoint": a.URL + "/token",
			"registration_endpoint": a.URL + "/register", "response_types_supported": []string{"code"},
			"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"}})
	})
	mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		in["client_id"] = "dogumentor-client"
		reply(w, 201, in)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		a.mu.Lock()
		defer a.mu.Unlock()
		if r.Form.Get("client_id") != "dogumentor-client" {
			reply(w, 401, map[string]any{"error": "invalid_client"})
			return
		}
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			if r.Form.Get("code") != "the-code" || r.Form.Get("code_verifier") == "" {
				reply(w, 400, map[string]any{"error": "invalid_grant"})
				return
			}
		case "refresh_token":
			if r.Form.Get("refresh_token") != a.refresh {
				reply(w, 400, map[string]any{"error": "invalid_grant"})
				return
			}
			a.renewals++
		}
		// As long as Atlassian's own, so the login takes several keychain items.
		suffix := strings.Repeat("x", 5000) + string(rune('a'+a.renewals))
		a.access, a.refresh = "access-"+suffix, "refresh-"+suffix
		reply(w, 200, map[string]any{"access_token": a.access, "refresh_token": a.refresh, "token_type": "Bearer", "expires_in": 3600})
	})
	srv := mcp.NewServer(&mcp.Implementation{Name: "atlassian", Version: "1"}, nil)
	answer := func(tool, text string) {
		srv.AddTool(&mcp.Tool{Name: tool, InputSchema: map[string]any{"type": "object"}}, func(_ context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var args map[string]any
			_ = json.Unmarshal(r.Params.Arguments, &args)
			a.set(func() {
				a.calls = append(a.calls, tool)
				a.args[tool] = args
				if q, ok := args["jql"].(string); ok {
					a.jql = q
				}
			})
			out := text
			if tool == "searchJiraIssuesUsingJql" && args["nextPageToken"] == "page-2" {
				out = `{"data":{"isLast":true,"issues":[{"key":"APP-2","fields":{"summary":"Second","status":{"name":"To Do","statusCategory":{"name":"To Do"}}}},{"key":"../evil","fields":{"summary":"No"}}]}}`
			}
			if tool == "getJiraIssue" {
				a.set(func() { out = strings.NewReplacer("ASSIGNEE", a.assignee, "LABELS", a.labels).Replace(text) })
			}
			if tool == "executeRead" {
				name, _ := args["name"].(string)
				inputs, _ := args["inputs"].(map[string]any)
				a.set(func() { a.args[name] = inputs })
				out = operations[name]
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: out}}, IsError: strings.HasPrefix(out, "Error")}, nil
		})
	}
	answer("getAccessibleAtlassianResources", `{"data":{"resources":[{"cloudId":"c1","url":"https://acme.atlassian.net","products":[{"id":"jira"}]},{"cloudId":"c2","url":"https://docs.atlassian.net","products":[{"id":"confluence"}]}]}}`)
	answer("searchJiraIssuesUsingJql", `{"data":{"isLast":false,"nextPageToken":"page-2","issues":[{"key":"APP-1","fields":{"summary":"First\nticket","status":{"name":"In Review","statusCategory":{"name":"In Progress"}},"priority":{"name":"High"},"issuetype":{"name":"Bug"},"created":"2026-12-16T10:31+0100","updated":"2026-12-23T15:31+0100","project":{"key":"APP","name":"The app"},"labels":["web"],"parent":{"key":"APP-9","fields":{"summary":"Epic"}}}}]}}`)
	answer("getJiraIssue", `{"data":{"key":"APP-1","fields":{"summary":"First","description":"## Steps","assignee":ASSIGNEE,"labels":LABELS,"issuelinks":[{"type":{"inward":"is blocked by","outward":"blocks"},"inwardIssue":{"key":"APP-3","fields":{"summary":"Blocker","status":{"name":"Done"}}}}]}}}`)
	answer("listJiraIssueComments", `{"data":{"total":70,"comments":[{"author":{"displayName":"Late"},"body":"b","created":"2026-12-02T10:00+0100"},{"author":{"displayName":"Early"},"body":"a","created":"2026-12-01T10:00+0100"}]}}`)
	answer("executeRead", "")
	answer("atlassianUserInfo", `{"data":{"accountId":"me"}}`)
	answer("editJiraIssue", `{"data":{}}`)
	answer("transitionJiraIssue", `{"data":{}}`)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		ok, deny := a.access != "" && r.Header.Get("Authorization") == "Bearer "+a.access, a.deny
		a.mu.Unlock()
		if deny && ok {
			reply(w, 403, map[string]any{"error": "blocked"})
			return
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+a.URL+`/.well-known/oauth-protected-resource/mcp"`)
			reply(w, 401, map[string]any{"error": "invalid_token"})
			return
		}
		h.ServeHTTP(w, r)
	})
	return a
}

// browser answers the sign-in page the way a browser would, with extra first.
func (a *atlassian) browser(t *testing.T, answer string) func(string) error {
	return func(page string) error {
		u, err := url.Parse(page)
		if err != nil {
			return err
		}
		q := u.Query()
		a.set(func() { a.scope = q.Get("scope") })
		go func() {
			for _, query := range []string{"code=stolen&state=wrong", answer + "&state=" + url.QueryEscape(q.Get("state"))} {
				res, err := http.Get(q.Get("redirect_uri") + "?" + query)
				if err != nil {
					t.Error(err)
					return
				}
				res.Body.Close()
				if wrong := strings.Contains(query, "wrong"); wrong != (res.StatusCode == http.StatusNotFound) {
					t.Errorf("%s answered %d", query, res.StatusCode)
				}
			}
		}()
		return nil
	}
}

func signedIn(t *testing.T) (*atlassian, *Client) {
	t.Helper()
	a := fake(t)
	c := newClient(a.URL+"/mcp", a.Client())
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err := c.SignIn(ctx, a.browser(t, "code=the-code"), false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.drop(nil) })
	return a, c
}

func TestSignInAndRead(t *testing.T) {
	a, c := signedIn(t)
	if strings.Contains(a.scope, "write") || !strings.Contains(a.scope, "offline_access") || !strings.Contains(a.scope, "read:jira") {
		t.Fatalf("asked for %q", a.scope)
	}
	sites, err := c.Sites(t.Context())
	if err != nil || len(sites) != 1 || sites[0].ID != "c1" {
		t.Fatalf("sites = %v, %v", sites, err)
	}
	mine, more, err := c.Mine(t.Context(), sites[0], Fields{})
	if err != nil || more || len(mine) != 2 {
		t.Fatalf("mine = %+v, %v, %v", mine, more, err)
	}
	first := mine[0]
	if first.Summary != "First ticket" || first.Category != "In Progress" || first.URL != "https://acme.atlassian.net/browse/APP-1" ||
		first.Updated.IsZero() || first.Parent == nil || first.Parent.Key != "APP-9" || mine[1].Project != "APP" {
		t.Fatalf("first = %+v", first)
	}
	if !strings.Contains(a.jql, "currentUser()") {
		t.Fatalf("jql = %s", a.jql)
	}
	i, err := c.Issue(t.Context(), sites[0], "APP-1", Fields{})
	if err != nil {
		t.Fatal(err)
	}
	if i.Description != "## Steps" || len(i.Links) != 1 || i.Links[0].Relation != "is blocked by" || i.CommentCount != 70 || i.Comments[0].Author != "Early" {
		t.Fatalf("issue = %+v", i)
	}
	for _, tool := range a.calls {
		if !slices.Contains([]string{"getAccessibleAtlassianResources", "searchJiraIssuesUsingJql", "getJiraIssue", "listJiraIssueComments"}, tool) {
			t.Errorf("called %s", tool)
		}
	}
	if _, err := c.Issue(t.Context(), sites[0], "../APP-1", Fields{}); err == nil {
		t.Error("took a bad ticket number")
	}
}

func TestLoginSurvivesARestart(t *testing.T) {
	a, _ := signedIn(t)
	for range 2 {
		c := newClient(a.URL+"/mcp", a.Client())
		if ok, err := c.SignedIn(); !ok || err != nil {
			t.Fatalf("signed in = %v, %v", ok, err)
		}
		if _, err := c.Sites(t.Context()); err != nil {
			t.Fatal(err)
		}
		c.drop(nil)
	}
	if a.renewals != 2 {
		t.Fatalf("renewed %d times", a.renewals)
	}
}

func TestRenewsWhenTheServerRefusesTheToken(t *testing.T) {
	a, c := signedIn(t)
	if _, err := c.Sites(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.set(func() { a.access = "revoked" })
	if _, err := c.Sites(t.Context()); err != nil {
		t.Fatal(err)
	}
	if a.renewals == 0 {
		t.Fatal("didn't renew")
	}
}

func TestLoginThatEnded(t *testing.T) {
	a, c := signedIn(t)
	a.set(func() { a.access, a.refresh = "revoked", "revoked" })
	if _, err := c.Sites(t.Context()); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
}

func TestBlockedByAdmin(t *testing.T) {
	a, c := signedIn(t)
	a.set(func() { a.deny = true })
	if _, err := c.Sites(t.Context()); !errors.Is(err, ErrRefused) {
		t.Fatalf("err = %v", err)
	}
}

func TestSignInRefusedAndCanceled(t *testing.T) {
	a := fake(t)
	c := newClient(a.URL+"/mcp", a.Client())
	err := c.SignIn(t.Context(), a.browser(t, "error=access_denied&error_description=You+said+no"), false)
	if err == nil || !strings.Contains(err.Error(), "You said no") {
		t.Fatalf("err = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	if err := c.SignIn(ctx, func(string) error { cancel(); return nil }, false); err == nil {
		t.Fatal("a canceled sign-in worked")
	}
	if ok, _ := c.SignedIn(); ok {
		t.Fatal("signed in")
	}
}

func TestSignOut(t *testing.T) {
	_, c := signedIn(t)
	if err := c.SignOut(); err != nil {
		t.Fatal(err)
	}
	if ok, _ := c.SignedIn(); ok {
		t.Fatal("still signed in")
	}
	if _, err := c.Sites(t.Context()); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
}
