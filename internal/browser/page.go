package browser

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
)

// Page is a tab.
type Page struct {
	b       *Browser
	target  string
	session string

	sizing   sync.Mutex
	mu       sync.Mutex
	problems []string
}

// Open opens a new, empty tab.
func (b *Browser) Open(ctx context.Context) (*Page, error) {
	p := &Page{b: b}
	var t struct {
		ID string `json:"targetId"`
	}
	if err := b.c.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &t); err != nil {
		return nil, err
	}
	p.target = t.ID
	var s struct {
		ID string `json:"sessionId"`
	}
	if err := b.c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": t.ID, "flatten": true}, &s); err != nil {
		return nil, err
	}
	p.session = s.ID
	for _, domain := range []string{"Page.enable", "Runtime.enable"} {
		if err := p.call(ctx, domain, nil, nil); err != nil {
			return nil, err
		}
	}
	return p, p.watch(ctx)
}

func (p *Page) call(ctx context.Context, method string, params, out any) error {
	return p.b.c.call(ctx, p.session, method, params, out)
}

// Go opens an address.
func (p *Page) Go(ctx context.Context, url string) error {
	var res struct {
		Error string `json:"errorText"`
	}
	if err := p.call(ctx, "Page.navigate", map[string]any{"url": url}, &res); err != nil {
		return err
	}
	if res.Error != "" {
		return errors.New(res.Error)
	}
	return nil
}

// Size sets the size of the page in CSS pixels, and how many screen pixels
// each of those has.
func (p *Page) Size(ctx context.Context, width, height int, scale float64) error {
	p.sizing.Lock()
	defer p.sizing.Unlock()
	return p.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{"width": width, "height": height, "deviceScaleFactor": scale, "mobile": false}, nil)
}

// Stream sends a JPEG each time the page looks different. The next one is
// made when show returns.
func (p *Page) Stream(ctx context.Context, maxWidth, maxHeight, quality int, show func(jpeg []byte)) error {
	p.b.c.handle(p.session, "Page.screencastFrame", func(raw json.RawMessage) {
		var f struct {
			Data    []byte `json:"data"`
			Session int    `json:"sessionId"`
		}
		if json.Unmarshal(raw, &f) == nil {
			show(f.Data)
		}
		_, _ = p.b.c.send(p.session, "Page.screencastFrameAck", map[string]any{"sessionId": f.Session}, nil)
	})
	return p.call(ctx, "Page.startScreencast", map[string]any{"format": "jpeg", "quality": quality, "maxWidth": maxWidth, "maxHeight": maxHeight, "everyNthFrame": 1}, nil)
}

// StopStream stops sending pictures.
func (p *Page) StopStream(ctx context.Context) error {
	p.b.c.handle(p.session, "Page.screencastFrame", nil)
	return p.call(ctx, "Page.stopScreencast", nil, nil)
}

// Input sends a mouse or key event as DevTools describes it. It doesn't wait
// for the page, so moving the mouse stays quick.
func (p *Page) Input(method string, event json.RawMessage) error {
	switch method {
	case "Input.dispatchMouseEvent", "Input.dispatchKeyEvent", "Input.insertText":
		_, err := p.b.c.send(p.session, method, event, nil)
		return err
	}
	return errors.New("unknown input")
}

// Eval runs JavaScript in the page and puts the answer into out.
func (p *Page) Eval(ctx context.Context, js string, out any) error {
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := p.call(ctx, "Runtime.evaluate", map[string]any{"expression": js, "returnByValue": true, "awaitPromise": true}, &res); err != nil {
		return err
	}
	if res.Exception != nil {
		return errors.New(res.Exception.Text)
	}
	if out == nil || len(res.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(res.Result.Value, out)
}

// Step goes back (-1) or forward (1) in the tab's history, if it can.
func (p *Page) Step(ctx context.Context, by int) error {
	var h struct {
		Current int `json:"currentIndex"`
		Entries []struct {
			ID int `json:"id"`
		} `json:"entries"`
	}
	if err := p.call(ctx, "Page.getNavigationHistory", nil, &h); err != nil {
		return err
	}
	if to := h.Current + by; to >= 0 && to < len(h.Entries) {
		return p.call(ctx, "Page.navigateToHistoryEntry", map[string]any{"entryId": h.Entries[to].ID}, nil)
	}
	return nil
}

// Reload loads the page again.
func (p *Page) Reload(ctx context.Context) error { return p.call(ctx, "Page.reload", nil, nil) }

// Where gives the page's address and title.
func (p *Page) Where(ctx context.Context) (url, title string, err error) {
	var t struct {
		Info struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		} `json:"targetInfo"`
	}
	err = p.b.c.call(ctx, "", "Target.getTargetInfo", map[string]any{"targetId": p.target}, &t)
	return t.Info.URL, t.Info.Title, err
}

// OnChange calls fn when the page went to another address or finished loading.
func (p *Page) OnChange(fn func()) {
	for _, event := range []string{"Page.frameNavigated", "Page.navigatedWithinDocument", "Page.loadEventFired"} {
		p.b.c.handle(p.session, event, func(json.RawMessage) { fn() })
	}
}

// OnDialog answers the page's alerts and questions, which stop it until then.
func (p *Page) OnDialog(answer func(kind, text string) bool) {
	p.b.c.handle(p.session, "Page.javascriptDialogOpening", func(raw json.RawMessage) {
		var d struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &d)
		_, _ = p.b.c.send(p.session, "Page.handleJavaScriptDialog", map[string]any{"accept": answer(d.Type, d.Message)}, nil)
	})
}
