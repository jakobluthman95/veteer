package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/browse"
	"github.com/jakobluthman95/dogumentor/internal/browser"
	"github.com/jakobluthman95/dogumentor/internal/devserver"
)

const (
	EventBrowserAgent = "browser:agent"

	agentCall  = 45 * time.Second
	agentQuiet = 30 * time.Second
)

var errStopped = errors.New("the user stopped agents from using the browser; don't try again until they say so")

// AgentUse tells what agents do with the browser.
type AgentUse struct {
	// Agent is who uses the browser now, if anyone does.
	Agent   string `json:"agent"`
	Stopped bool   `json:"stopped"`
	// Asking is who wants to open Site, which isn't on this computer.
	Asking string `json:"asking"`
	Site   string `json:"site"`
}

// agentUse is the part of the browser service for agents. BrowserService.mu
// guards it, except turn.
type agentUse struct {
	AgentUse
	turn    chan struct{}
	cancel  context.CancelFunc
	quiet   *time.Timer
	answer  chan bool
	allowed map[string]bool
	// driving is on from an agent's action until the user does something.
	driving bool
	blocked string
	sized   bool
}

func newBrowserService(reviews *ReviewService) *BrowserService {
	return &BrowserService{reviews: reviews, agent: agentUse{turn: make(chan struct{}, 1), allowed: map[string]bool{}}}
}

// forAgents tells whether agents may be at an address, and its host.
func (s *BrowserService) forAgents(address string) (host string, ok bool) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return address, false
	}
	host = strings.ToLower(u.Hostname())
	s.mu.Lock()
	defer s.mu.Unlock()
	return host, devserver.Here(host) || s.agent.allowed[host]
}

// mayGo is asked before the page goes anywhere. The user goes where they want.
func (s *BrowserService) mayGo(address string) bool {
	host, ok := s.forAgents(address)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ok || !s.agent.driving {
		return true
	}
	s.agent.blocked = host
	return false
}

// userActs notes that the user, not an agent, does the next thing.
func (s *BrowserService) userActs() {
	s.mu.Lock()
	s.agent.driving = false
	s.mu.Unlock()
}

// change changes what the app shows about agents.
func (s *BrowserService) change(fn func(a *agentUse)) {
	s.mu.Lock()
	before := s.agent.AgentUse
	fn(&s.agent)
	now := s.agent.AgentUse
	s.mu.Unlock()
	if app := application.Get(); app != nil && now != before {
		b, _ := json.Marshal(now)
		app.Event.Emit(EventBrowserAgent, string(b))
	}
}

// Agents tells what agents do with the browser.
func (s *BrowserService) Agents() AgentUse {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agent.AgentUse
}

// StopAgents keeps agents out of the browser, or lets them in again.
func (s *BrowserService) StopAgents(stop bool) {
	s.change(func(a *agentUse) {
		a.Stopped = stop
		if stop {
			a.Agent = ""
			if a.cancel != nil {
				a.cancel()
			}
		}
	})
	if stop {
		s.AnswerSite(s.Agents().Site, false)
	}
}

// AnswerSite lets agents open the site they asked for, or not. It counts until
// the app quits.
func (s *BrowserService) AnswerSite(site string, allow bool) {
	s.change(func(a *agentUse) {
		if site == "" || a.Site != site {
			return
		}
		if allow {
			a.allowed[site] = true
		}
		if a.answer != nil {
			a.answer <- allow
			a.answer = nil
		}
		a.Asking, a.Site = "", ""
	})
}

func (s *BrowserService) askSite(ctx context.Context, agent, site string) error {
	answer := make(chan bool, 1)
	s.change(func(a *agentUse) { a.Asking, a.Site, a.answer = agent, site, answer })
	select {
	case ok := <-answer:
		if ok {
			return nil
		}
		return fmt.Errorf("the user didn't allow %s; don't ask for it again unless they tell you to", site)
	case <-time.After(browse.AnswerTime):
		return fmt.Errorf("%s isn't on this computer, so Dogumentor asked the user to allow it. They haven't answered yet: tell them that the question is in the app, and try again when they've allowed it", site)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// handleAgent serves agents' requests on the socket.
func (s *BrowserService) handleAgent(w http.ResponseWriter, req *http.Request) {
	var in browse.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 1<<20)).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	out, err := s.forAgent(req.Context(), in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	writeJSON(w, out)
}

func (s *BrowserService) forAgent(ctx context.Context, in browse.Request) (out *browse.Result, err error) {
	select {
	case s.agent.turn <- struct{}{}:
		defer func() { <-s.agent.turn }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if s.Agents().Stopped {
		return nil, errStopped
	}
	defer func() {
		if s.Agents().Stopped {
			out, err = nil, errStopped
		}
	}()
	s.mu.Lock()
	s.agent.cancel = cancel
	s.mu.Unlock()
	if in.Agent == "" {
		in.Agent = "An agent"
	}
	if in.Do == browse.Open {
		if in.Address, err = webAddress(in.Address); err != nil {
			return nil, err
		}
		if host, ok := s.forAgents(in.Address); !ok {
			if err := s.askSite(ctx, in.Agent, host); err != nil {
				return nil, err
			}
		}
	}
	if _, err := s.Start(s.scale()); err != nil {
		return nil, err
	}
	p, err := s.current()
	if err != nil {
		return nil, err
	}
	ctx, done := context.WithTimeout(ctx, agentCall)
	defer done()
	s.mu.Lock()
	sized := s.agent.sized
	s.agent.sized, s.agent.blocked = true, ""
	s.mu.Unlock()
	if !sized {
		if err := p.Size(ctx, 1280, 800, 0); err != nil {
			return nil, err
		}
	}
	if in.Do != browse.Open {
		if err := s.mayUse(ctx, p); err != nil {
			return nil, err
		}
	}
	s.change(func(a *agentUse) {
		if a.Stopped {
			return
		}
		a.Agent, a.driving = in.Agent, true
		if a.quiet != nil {
			a.quiet.Stop()
		}
		a.quiet = time.AfterFunc(agentQuiet+agentCall, s.agentsQuiet)
	})
	defer func() {
		s.mu.Lock()
		if s.agent.quiet != nil {
			s.agent.quiet.Reset(agentQuiet)
		}
		s.mu.Unlock()
	}()
	if s.Agents().Stopped {
		return nil, errStopped
	}
	if err := s.act(ctx, p, in); err != nil {
		if host := s.wasBlocked(); host != "" {
			return nil, fmt.Errorf("the page sent the browser on to %s, which isn't on this computer; open it with its own address to ask the user", host)
		}
		return nil, err
	}
	return s.look(ctx, p, in)
}

func (s *BrowserService) agentsQuiet() { s.change(func(a *agentUse) { a.Agent = "" }) }

func (s *BrowserService) wasBlocked() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agent.blocked
}

// mayUse refuses pages that agents may not be at, such as a site that the user
// opened.
func (s *BrowserService) mayUse(ctx context.Context, p *browser.Page) error {
	at, _, err := p.Where(ctx)
	if err != nil {
		return err
	}
	if at == "" || at == "about:blank" {
		return errors.New("no page is open yet; open one first")
	}
	if strings.HasPrefix(at, "chrome-error:") {
		return errors.New("the page didn't load; open an address again")
	}
	if host, ok := s.forAgents(at); !ok {
		return fmt.Errorf("the browser is at %s, which isn't on this computer, and the user hasn't allowed agents there; open that address to ask them", host)
	}
	return nil
}

func (s *BrowserService) act(ctx context.Context, p *browser.Page, in browse.Request) error {
	at := browser.Point{X: -1}
	if in.X != nil && in.Y != nil {
		at = browser.Point{X: *in.X, Y: *in.Y}
	}
	switch in.Do {
	case browse.Click, browse.Hover:
		if in.Ref != 0 {
			var err error
			if at, err = p.Find(ctx, in.Ref); err != nil {
				return err
			}
		}
		if at.X < 0 {
			return errors.New("say what to " + in.Do + ": a ref, or x and y")
		}
		s.tell(map[string]any{"type": "agent", "x": at.X, "y": at.Y})
	case browse.Type:
		if in.Ref == 0 {
			return errors.New("say which field to type in, by its ref")
		}
	}
	switch in.Do {
	case browse.Open:
		err := p.Go(ctx, in.Address)
		if err != nil && strings.Contains(err.Error(), "ERR_CONNECTION_REFUSED") {
			return fmt.Errorf("nothing answers at %s; is the server running?%s", in.Address, s.runningNow())
		}
		return err
	case browse.Look:
		return nil
	case browse.Click:
		return p.Click(ctx, at)
	case browse.Hover:
		return p.Hover(ctx, at)
	case browse.Type:
		if err := p.Fill(ctx, in.Ref, in.Text); err != nil || !in.Enter {
			return err
		}
		return p.Press(ctx, "Enter")
	case browse.Press:
		return p.Press(ctx, in.Key)
	case browse.Scroll:
		var v struct{ Width, Height float64 }
		if err := p.Eval(ctx, `({Width: innerWidth, Height: innerHeight})`, &v); err != nil {
			return err
		}
		if at.X < 0 {
			at = browser.Point{X: v.Width / 2, Y: v.Height / 2}
		}
		if in.By == 0 {
			in.By = v.Height * 0.8
		}
		return p.Scroll(ctx, at, in.By)
	case browse.Back:
		return p.Step(ctx, -1)
	case browse.Forward:
		return p.Step(ctx, 1)
	case browse.Reload:
		return p.Reload(ctx)
	}
	return fmt.Errorf("unknown action %q; use click, hover, type, press, scroll, back, forward or reload", in.Do)
}

func (s *BrowserService) look(ctx context.Context, p *browser.Page, in browse.Request) (*browse.Result, error) {
	loaded := p.Settle(ctx)
	ref := 0
	if in.Do == browse.Look {
		ref = in.Ref
	}
	out := &browse.Result{}
	var err error
	if out.Outline, out.More, err = p.Outline(ctx, ref); err != nil {
		return nil, err
	}
	if in.Picture {
		if out.Picture, err = p.View(ctx); err != nil {
			return nil, err
		}
	}
	out.Problems = p.Problems()
	// The page may have gone somewhere else meanwhile, so this comes last.
	if err := s.mayUse(ctx, p); err != nil {
		return nil, err
	}
	if out.URL, out.Title, err = p.Where(ctx); err != nil {
		return nil, err
	}
	if !loaded {
		out.Notes = append(out.Notes, "The page is still loading; look again in a moment.")
	}
	if host := s.wasBlocked(); host != "" {
		out.Notes = append(out.Notes, fmt.Sprintf("The page tried to go to %q, which isn't on this computer, so it stayed here. Open that address to ask the user.", host))
	}
	return out, nil
}

// scale is how many screen pixels a CSS pixel has where the window is.
func (s *BrowserService) scale() float64 {
	if s.reviews != nil && s.reviews.win != nil {
		if screen, err := s.reviews.win.GetScreen(); err == nil && screen != nil && screen.ScaleFactor > 0 {
			return float64(screen.ScaleFactor)
		}
	}
	return 2
}
