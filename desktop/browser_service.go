package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/browser"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

const browserCall = 15 * time.Second

// BrowserService shows a page of a Chromium browser that runs in the
// background. The pictures and the input go over a local WebSocket.
type BrowserService struct {
	mu      sync.Mutex
	b       *browser.Browser
	page    *browser.Page
	ln      net.Listener
	token   string
	viewers map[*viewer]bool

	reviews *ReviewService
	agent   agentUse
	servers serverState
}

// BrowserView says where the pictures of the page come from.
type BrowserView struct {
	Socket string `json:"socket"`
}

type viewer struct {
	ws    *websocket.Conn
	shown chan struct{}
	frame chan []byte
}

func (s *BrowserService) ServiceShutdown() error {
	s.mu.Lock()
	b, ln := s.b, s.ln
	s.b, s.page, s.ln = nil, nil, nil
	s.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	if b != nil {
		b.Close()
	}
	return nil
}

// Start runs the browser if it isn't running. Scale is how many screen pixels
// a CSS pixel has.
func (s *BrowserService) Start(scale float64) (*BrowserView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.b != nil {
		select {
		case <-s.b.Done():
			s.b, s.page = nil, nil
		default:
		}
	}
	if s.ln == nil {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		s.ln, s.token, s.viewers = ln, rand.Text(), map[*viewer]bool{}
		go func() { _ = http.Serve(ln, http.HandlerFunc(s.serve)) }()
	}
	if s.b == nil {
		path, err := browser.Find()
		if err != nil {
			return nil, err
		}
		if s.b, err = browser.Start(path, filepath.Join(setup.ConfigDir(), "browser"), min(max(scale, 1), 3)); err != nil {
			s.b = nil
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), browserCall)
		defer cancel()
		if s.page, err = s.b.Open(ctx); err != nil {
			s.b.Close()
			s.b = nil
			return nil, err
		}
		s.agent.sized = false
		if err = s.page.Guard(ctx, s.mayGo); err != nil {
			s.b.Close()
			s.b, s.page = nil, nil
			return nil, err
		}
		s.page.OnChange(s.tellWhere)
		s.page.OnDialog(func(kind, text string) bool {
			s.tell(map[string]any{"type": "dialog", "kind": kind, "text": text})
			return kind == "alert" || kind == "beforeunload"
		})
	}
	return &BrowserView{Socket: "ws://" + s.ln.Addr().String() + "/" + s.token}, nil
}

func (s *BrowserService) current() (*browser.Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.page == nil {
		return nil, errors.New("the browser isn't running")
	}
	return s.page, nil
}

func (s *BrowserService) tell(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for v := range s.viewers {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = v.ws.Write(ctx, websocket.MessageText, b)
		}()
	}
}

func (s *BrowserService) tellWhere() {
	p, err := s.current()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// An address that didn't answer stays in the field, to try it again.
	if at, title, err := p.Where(ctx); err == nil && !strings.HasPrefix(at, "chrome-error:") {
		s.tell(map[string]any{"type": "at", "url": at, "title": title})
	}
}

// serve is the WebSocket of the app's own page. Without the token, which only
// that page gets, nothing else on the computer can watch or type.
func (s *BrowserService) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	ok := r.URL.Path == "/"+s.token
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{"wails://localhost", "http://wails.localhost", "localhost"}})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	p, err := s.current()
	if err != nil {
		return
	}
	v := &viewer{ws: ws, shown: make(chan struct{}, 1), frame: make(chan []byte, 1)}
	s.mu.Lock()
	s.viewers[v] = true
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(r.Context())
	defer func() {
		cancel()
		s.mu.Lock()
		delete(s.viewers, v)
		left := len(s.viewers)
		s.mu.Unlock()
		if left == 0 {
			stop, done := context.WithTimeout(context.Background(), time.Second)
			defer done()
			_ = p.StopStream(stop)
		}
	}()
	go v.show(ctx)
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var m struct {
			Type   string          `json:"type"`
			Method string          `json:"method"`
			Event  json.RawMessage `json:"event"`
			Width  int             `json:"width"`
			Height int             `json:"height"`
			Scale  float64         `json:"scale"`
		}
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.Type {
		case "shown":
			select {
			case v.shown <- struct{}{}:
			default:
			}
		case "input":
			if m.Method != "Input.dispatchMouseEvent" || strings.Contains(string(m.Event), `"mousePressed"`) {
				s.userActs()
			}
			_ = p.Input(m.Method, m.Event)
		case "size":
			if m.Width < 50 || m.Height < 50 || m.Width > 8000 || m.Height > 8000 {
				continue
			}
			s.mu.Lock()
			s.agent.sized = true
			s.mu.Unlock()
			_ = p.Size(ctx, m.Width, m.Height, 0)
			_ = p.StopStream(ctx)
			_ = p.Stream(ctx, int(float64(m.Width)*m.Scale), int(float64(m.Height)*m.Scale), 85, v.offer)
			s.tellWhere()
		}
	}
}

// offer passes a picture on, instead of an older one that wasn't sent yet.
func (v *viewer) offer(b []byte) {
	select {
	case <-v.frame:
	default:
	}
	v.frame <- b
}

// show sends pictures as fast as the app draws them.
func (v *viewer) show(ctx context.Context) {
	for {
		select {
		case b := <-v.frame:
			if v.ws.Write(ctx, websocket.MessageBinary, b) != nil {
				return
			}
			select {
			case <-v.shown:
			case <-time.After(250 * time.Millisecond):
			case <-ctx.Done():
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (s *BrowserService) with(fn func(ctx context.Context, p *browser.Page) error) error {
	p, err := s.current()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), browserCall)
	defer cancel()
	return fn(ctx, p)
}

// webAddress completes what the user typed: a port, a host or a whole address.
func webAddress(text string) (string, error) {
	text = strings.TrimSpace(text)
	if port, _, _ := strings.Cut(text, "/"); port != "" && strings.Trim(port, "0123456789") == "" {
		text = "localhost:" + text
	}
	if !strings.Contains(text, "://") {
		scheme := "https://"
		if host, _, _ := strings.Cut(strings.FieldsFunc(text+"/", func(r rune) bool { return r == '/' })[0], ":"); host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host) != nil {
			scheme = "http://"
		}
		text = scheme + text
	}
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("that isn't a web address")
	}
	return u.String(), nil
}

// Go opens an address.
func (s *BrowserService) Go(address string) error {
	if strings.Trim(address, " /") == "" {
		return errors.New("type an address")
	}
	to, err := webAddress(address)
	if err != nil {
		return err
	}
	s.userActs()
	if _, err := s.Start(s.scale()); err != nil {
		return err
	}
	return s.with(func(ctx context.Context, p *browser.Page) error { return p.Go(ctx, to) })
}

// Step goes back (-1) or forward (1).
func (s *BrowserService) Step(by int) error {
	s.userActs()
	return s.with(func(ctx context.Context, p *browser.Page) error { return p.Step(ctx, by) })
}

func (s *BrowserService) Reload() error {
	s.userActs()
	return s.with(func(ctx context.Context, p *browser.Page) error { return p.Reload(ctx) })
}

// RightClick clicks with the right button, and tells what to make a menu for.
func (s *BrowserService) RightClick(x, y float64) (spot *browser.Spot, err error) {
	err = s.with(func(ctx context.Context, p *browser.Page) error { spot, err = p.RightClick(ctx, x, y); return err })
	return spot, err
}

// Selected gives the text that is marked on the page.
func (s *BrowserService) Selected() (text string, err error) {
	err = s.with(func(ctx context.Context, p *browser.Page) error { text, err = p.Selected(ctx); return err })
	return text, err
}

// Edit selects everything, or removes what's selected.
func (s *BrowserService) Edit(command string) error {
	if command != "selectAll" && command != "deleteBackward" {
		return errors.New("unknown command")
	}
	return s.with(func(_ context.Context, p *browser.Page) error { return p.Do(command) })
}

// ElementAt describes the element at a point of the view.
func (s *BrowserService) ElementAt(x, y float64) (el *browser.Element, err error) {
	err = s.with(func(ctx context.Context, p *browser.Page) error { el, err = p.At(ctx, x, y); return err })
	return el, err
}

// ElementsIn describes the elements inside a part of the view.
func (s *BrowserService) ElementsIn(r browser.Rect) (list []browser.Element, err error) {
	err = s.with(func(ctx context.Context, p *browser.Page) error { list, err = p.In(ctx, r); return err })
	return list, err
}

// Picture takes a picture of a part of the view, as a data URL.
func (s *BrowserService) Picture(r browser.Rect) (data string, err error) {
	err = s.with(func(ctx context.Context, p *browser.Page) error {
		b, err := p.Shot(ctx, r)
		data = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		return err
	})
	return data, err
}

var _ application.ServiceShutdown = (*BrowserService)(nil)
