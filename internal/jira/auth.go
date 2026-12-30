// Package jira reads the user's Jira tickets. It signs in to Atlassian in the
// browser and talks to Atlassian's MCP server, since that takes apps without
// a client secret; the login is Dogumentor's own and no agent is involved.
// It asks for access to read. Access to change tickets is asked for apart, once
// the user wants that, and only the changes in change.go are ever made.
package jira

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// Endpoint is Atlassian's MCP server.
const Endpoint = "https://mcp.atlassian.com/v2/mcp"

// scopes are what the sign-in asks for, out of those the server offers.
var scopes = []string{"read:me", "read:account", "read:jira:agent-interface", "search:jira:agent-interface", "offline_access"}

const writeScope = "write:jira:agent-interface"

var (
	// ErrSignedOut means there's no login, or Atlassian doesn't take it anymore.
	ErrSignedOut = errors.New("you aren't signed in to Jira")
	// ErrReadOnly means the user hasn't let Dogumentor change tickets.
	ErrReadOnly = errors.New("Dogumentor may only read from Jira so far")
	// ErrRefused means the login works but may not be used for this.
	ErrRefused = errors.New("Atlassian refused access: your Atlassian admin may have to allow Dogumentor")
)

// tokens hands out access tokens from the saved login and renews them.
type tokens struct {
	client *http.Client

	mu    sync.Mutex
	token *oauth2.Token
}

func (t *tokens) TokenSource(context.Context) (oauth2.TokenSource, error) { return t, nil }

func (t *tokens) Token() (*oauth2.Token, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token.Valid() {
		return t.token, nil
	}
	// Read again each time: Atlassian gives a new refresh token with every
	// renewal, and another Dogumentor may have been the last to renew.
	l, err := loadLogin()
	if err != nil {
		return nil, err
	}
	cfg := oauth2.Config{ClientID: l.ClientID, ClientSecret: l.ClientSecret, Endpoint: oauth2.Endpoint{TokenURL: l.TokenURL, AuthStyle: l.AuthStyle}}
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), oauth2.HTTPClient, t.client), 30*time.Second)
	defer cancel()
	tok, err := cfg.TokenSource(ctx, &oauth2.Token{RefreshToken: l.RefreshToken}).Token()
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) && refused.Response != nil && refused.Response.StatusCode < 500 && refused.Response.StatusCode != http.StatusTooManyRequests {
		return nil, ErrSignedOut
	}
	if err != nil {
		return nil, fmt.Errorf("renewing the Jira login: %w", err)
	}
	if tok.RefreshToken != "" && tok.RefreshToken != l.RefreshToken {
		l.RefreshToken = tok.RefreshToken
		if err := saveLogin(l); err != nil {
			return nil, err
		}
	}
	t.token = tok
	return tok, nil
}

// Authorize is called when the server refuses a request. It drops the access
// token, so the next try renews it, and never opens a browser.
func (t *tokens) Authorize(_ context.Context, _ *http.Request, resp *http.Response) error {
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusForbidden {
		return ErrRefused
	}
	t.mu.Lock()
	t.token = nil
	t.mu.Unlock()
	_, err := t.Token()
	return err
}

func (t *tokens) set(tok *oauth2.Token) {
	t.mu.Lock()
	t.token = tok
	t.mu.Unlock()
}

// callback waits for the browser to come back after the sign-in.
type callback struct {
	url     string
	servers []*http.Server
	results chan *auth.AuthorizationResult
	refused chan error

	mu    sync.Mutex
	state string
}

func listen() (*callback, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("can't wait for the browser's answer: %w", err)
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	c := &callback{url: "http://localhost:" + port + "/callback", results: make(chan *auth.AuthorizationResult, 1), refused: make(chan error, 1)}
	c.serve(l)
	// The browser may take localhost to be the IPv6 address.
	if l6, err := net.Listen("tcp6", "[::1]:"+port); err == nil {
		c.serve(l6)
	}
	return c, nil
}

func (c *callback) serve(l net.Listener) {
	srv := &http.Server{Handler: c, ReadHeaderTimeout: 10 * time.Second}
	c.servers = append(c.servers, srv)
	go func() { _ = srv.Serve(l) }()
}

func (c *callback) close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, s := range c.servers {
		_ = s.Shutdown(ctx)
	}
}

func (c *callback) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c.mu.Lock()
	expected := c.state != "" && q.Get("state") == c.state
	c.mu.Unlock()
	if r.Method != http.MethodGet || r.URL.Path != "/callback" || !expected {
		http.NotFound(w, r)
		return
	}
	title, text := "You're signed in to Jira", "Go back to Dogumentor. You can close this tab."
	if e := q.Get("error"); e != "" || q.Get("code") == "" {
		why := q.Get("error_description")
		if why == "" {
			why = e
		}
		title, text = "The sign-in didn't work", why
		select {
		case c.refused <- fmt.Errorf("the sign-in didn't work: %s", why):
		default:
		}
	} else {
		select {
		case c.results <- &auth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}:
		default:
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	fmt.Fprintf(w, `<!doctype html><html lang="en"><title>%[1]s</title><style>body{font:16px system-ui;display:grid;place-content:center;min-height:90vh;text-align:center;color-scheme:light dark}</style><main><h1>%[1]s</h1><p>%[2]s</p></main></html>`,
		html.EscapeString(title), html.EscapeString(text))
}

// signIn is the handler for one sign-in. When it's done, the login is in the
// keychain and t has the access token.
func signIn(cb *callback, client *http.Client, open func(url string) error, t *tokens, write bool) (auth.OAuthHandler, error) {
	return auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		Client:      client,
		RedirectURL: cb.url,
		DynamicClientRegistrationConfig: &auth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName:              "Dogumentor",
			RedirectURIs:            []string{cb.url},
			GrantTypes:              []string{"authorization_code", "refresh_token"},
			ResponseTypes:           []string{"code"},
			TokenEndpointAuthMethod: "none",
		}},
		RequestRefreshToken:   true,
		AcceptUnadvertisedIss: true,
		ScopeFilter: func(offered []string) []string {
			want := slices.Clone(scopes)
			if write {
				want = append(want, writeScope)
			}
			return slices.DeleteFunc(want, func(s string) bool { return !slices.Contains(offered, s) })
		},
		AuthorizationCodeFetcher: func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			u, err := url.Parse(args.URL)
			if err != nil {
				return nil, err
			}
			if u.Scheme != "https" && client == http.DefaultClient {
				return nil, errors.New("Atlassian's sign-in page isn't secure")
			}
			cb.mu.Lock()
			cb.state = u.Query().Get("state")
			cb.mu.Unlock()
			if err := open(args.URL); err != nil {
				return nil, fmt.Errorf("can't open the browser: %w", err)
			}
			select {
			case r := <-cb.results:
				return r, nil
			case err := <-cb.refused:
				return nil, err
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
		NewTokenSource: func(_ context.Context, cfg *oauth2.Config, tok *oauth2.Token) (oauth2.TokenSource, error) {
			if tok.RefreshToken == "" {
				return nil, errors.New("Atlassian gave no way to renew the login")
			}
			granted, _ := tok.Extra("scope").(string)
			if write && granted != "" && !slices.Contains(strings.Fields(granted), writeScope) {
				return nil, errors.New("Atlassian didn't give access to change tickets: your Atlassian admin may have to allow it")
			}
			if err := saveLogin(login{Write: write, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, TokenURL: cfg.Endpoint.TokenURL,
				AuthStyle: cfg.Endpoint.AuthStyle, RefreshToken: tok.RefreshToken}); err != nil {
				return nil, err
			}
			t.set(tok)
			return t, nil
		},
	})
}
