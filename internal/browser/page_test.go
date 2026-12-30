package browser

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testPage = `<!doctype html><title>Test</title><style>body{margin:0;font:16px sans-serif}#top{height:100px;background:#fff}
#spin{width:80px;height:80px;background:teal}#spin.on{animation:s 1s linear infinite}@keyframes s{to{transform:translateX(600px) rotate(1turn)}}</style>
<div id=top onmousedown="this.style.background=this.style.background=='black'?'white':'black'">Press</div><div id=spin></div><input id=name>` +
	`<script>for(let i=0;i<400;i++){const p=document.createElement('p');p.textContent='Line '+i+' with some words to draw on the page';document.body.append(p)}</script>`

func openTest(t *testing.T) *Page {
	path, err := Find()
	if err != nil {
		t.Skip(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, testPage)
	}))
	t.Cleanup(srv.Close)
	start := time.Now()
	b, err := Start(path, t.TempDir(), 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	p, err := b.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Size(t.Context(), 1200, 800, 0); err != nil {
		t.Fatal(err)
	}
	if err := p.Go(t.Context(), srv.URL); err != nil {
		t.Fatal(err)
	}
	for ready := false; !ready; time.Sleep(10 * time.Millisecond) {
		_ = p.Eval(t.Context(), `document.readyState === "complete" && !!document.querySelector("#top")`, &ready)
	}
	t.Logf("started in %v", time.Since(start).Round(time.Millisecond))
	return p
}

func TestPage(t *testing.T) {
	p := openTest(t)
	pictures := make(chan []byte, 100)
	if err := p.Stream(t.Context(), 2400, 1600, 80, func(b []byte) { pictures <- b }); err != nil {
		t.Fatal(err)
	}
	next := func() []byte {
		select {
		case b := <-pictures:
			return b
		case <-time.After(5 * time.Second):
			t.Fatal("no picture")
			return nil
		}
	}
	if c, err := jpeg.DecodeConfig(bytes.NewReader(next())); err != nil || c.Width != 2400 || c.Height != 1600 {
		t.Errorf("the picture isn't as sharp as the screen: %dx%d, %v", c.Width, c.Height, err)
	}

	send := func(method string, event map[string]any) {
		b, _ := json.Marshal(event)
		if err := p.Input(method, b); err != nil {
			t.Fatal(err)
		}
	}
	press := func(x, y int) {
		for _, kind := range []string{"mousePressed", "mouseReleased"} {
			send("Input.dispatchMouseEvent", map[string]any{"type": kind, "x": x, "y": y, "button": "left", "clickCount": 1})
		}
	}
	press(300, 50)
	next()
	press(20, 190)
	send("Input.dispatchKeyEvent", map[string]any{"type": "keyDown", "key": "å", "text": "å"})
	var got [2]string
	for end := time.Now().Add(5 * time.Second); got != [2]string{"black", "å"}; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("clicking and typing gave %q", got)
		}
		_ = p.Eval(t.Context(), `[document.querySelector("#top").style.background, document.querySelector("#name").value]`, &got)
	}
	if p.Input("Browser.close", nil) == nil {
		t.Error("the page's input can do anything")
	}

	el, err := p.At(t.Context(), 300, 50)
	if err != nil || el == nil || el.Selector != "#top" || el.Text != "Press" || el.Height != 100 {
		t.Errorf("at the top: %+v, %v", el, err)
	}
	list, err := p.In(t.Context(), Rect{Width: 1200, Height: 185})
	if err != nil || len(list) != 2 || list[1].Selector != "#spin" || list[0].Around {
		t.Errorf("in the area: %+v, %v", list, err)
	}
	for _, c := range []struct {
		r    Rect
		want string
	}{{Rect{X: 200, Y: 20, Width: 50, Height: 40}, "#top"}, {Rect{X: 200, Y: 60, Width: 50, Height: 80}, "body"}} {
		list, err = p.In(t.Context(), c.r)
		if err != nil || len(list) != 1 || list[0].Selector != c.want || !list[0].Around {
			t.Errorf("around %+v: %+v, %v", c.r, list, err)
		}
	}
	shot, err := p.Shot(t.Context(), Rect{X: 0, Y: 100, Width: 80, Height: 80})
	if c, decoded := png.DecodeConfig(bytes.NewReader(shot)); err != nil || decoded != nil || c.Width != 160 {
		t.Errorf("a picture of an area: %+v, %v", c, err)
	}
}
