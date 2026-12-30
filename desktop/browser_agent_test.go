package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/browse"
	"github.com/jakobluthman95/dogumentor/internal/browser"
)

func TestAgentsNeedPermissionForSites(t *testing.T) {
	s := newBrowserService(nil)
	if s.mayGo("https://example.com/") != true {
		t.Error("the user was kept from a site")
	}
	s.agent.driving = true
	if s.mayGo("https://example.com/") || s.wasBlocked() != "example.com" {
		t.Error("an agent got to a site without permission")
	}
	if s.mayGo("http://user@example.com:80/#@localhost") || s.mayGo("file:///etc/passwd") {
		t.Error("an agent got around the check")
	}
	ask := func(allow bool) error {
		done := make(chan error, 1)
		go func() { done <- s.askSite(context.Background(), "Agent", "example.com") }()
		for s.Agents().Site == "" {
			time.Sleep(time.Millisecond)
		}
		s.AnswerSite("other.com", true)
		s.AnswerSite("example.com", allow)
		return <-done
	}
	if err := ask(false); err == nil || s.mayGo("https://example.com/") {
		t.Errorf("a refused site is open: %v", err)
	}
	if err := ask(true); err != nil || !s.mayGo("https://example.com/") || s.mayGo("https://sub.example.com/") || s.mayGo("https://other.com/") {
		t.Errorf("an allowed site isn't open, or others are: %v", err)
	}
	s.StopAgents(true)
	if _, err := s.forAgent(context.Background(), browse.Request{Do: browse.Look}); err != errStopped {
		t.Errorf("stopped agents got %v", err)
	}
}

func TestAgentBrowses(t *testing.T) {
	if _, err := browser.Find(); err != nil {
		t.Skip(err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<title>Shop</title><button onclick="this.textContent='Added'">Add</button><a href="http://blocked.invalid/">Out</a>`)
	}))
	defer srv.Close()
	s := newBrowserService(nil)
	defer func() { _ = s.ServiceShutdown() }()
	ask := func(in browse.Request) (*browse.Result, error) { return s.forAgent(context.Background(), in) }
	if _, err := ask(browse.Request{Do: browse.Look}); err == nil || !strings.Contains(err.Error(), "no page") {
		t.Errorf("looking at nothing: %v", err)
	}
	out, err := ask(browse.Request{Do: browse.Open, Address: srv.URL, Picture: true})
	if err != nil || out.Title != "Shop" || len(out.Picture) == 0 || !strings.Contains(out.Outline, `button "Add"`) {
		t.Fatalf("open = %+v, %v", out, err)
	}
	ref := func(name string) (n int) {
		_, rest, _ := strings.Cut(out.Outline, name)
		_, rest, _ = strings.Cut(rest, "[")
		_, _ = fmt.Sscan(strings.SplitN(rest, "]", 2)[0], &n)
		return n
	}
	if out, err := ask(browse.Request{Do: browse.Click, Ref: ref(`button "Add"`)}); err != nil || !strings.Contains(out.Outline, `button "Added"`) {
		t.Errorf("click = %+v, %v", out, err)
	}
	if out, err := ask(browse.Request{Do: browse.Click, Ref: ref(`link "Out"`)}); err != nil || len(out.Notes) != 1 || !strings.Contains(out.Notes[0], "blocked.invalid") {
		t.Errorf("leaving = %+v, %v", out, err)
	}
	if _, err := ask(browse.Request{Do: "fly"}); err == nil {
		t.Error("an unknown action passed")
	}
	if _, err := ask(browse.Request{Do: browse.Open, Address: "localhost:1"}); err == nil || !strings.Contains(err.Error(), "didn't") && !strings.Contains(err.Error(), "server") && !strings.Contains(err.Error(), "UNSAFE_PORT") {
		t.Errorf("no server: %v", err)
	}
}
