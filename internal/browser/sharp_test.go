package browser

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPicturesStaySharp(t *testing.T) {
	p := openTest(t)
	ctx := t.Context()
	var mu sync.Mutex
	var sizes []string
	show := func(b []byte) {
		c, _ := jpeg.DecodeConfig(bytes.NewReader(b))
		mu.Lock()
		sizes = append(sizes, fmt.Sprintf("%dx%d", c.Width, c.Height))
		mu.Unlock()
	}
	after := func(what, want string, do func() error) {
		t.Helper()
		mu.Lock()
		sizes = nil
		mu.Unlock()
		if err := do(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(400 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		t.Log(what, sizes)
		for i, s := range sizes {
			// While the size changes, a picture of the old one may still come.
			if s != want && (i == len(sizes)-1 || !strings.HasPrefix(what, "resize")) {
				t.Errorf("%s: a picture of %s, want %s", what, s, want)
			}
		}
	}
	resize := func(w, h int) func() error {
		return func() error {
			if err := p.Size(ctx, w, h, 0); err != nil {
				return err
			}
			_ = p.StopStream(ctx)
			return p.Stream(ctx, w*2, h*2, 85, show)
		}
	}
	after("start", "2400x1600", resize(1200, 800))
	after("agent's picture", "2400x1600", func() error { _, err := p.View(ctx); return err })
	after("picked part", "2400x1600", func() error { _, err := p.Shot(ctx, Rect{X: 10, Y: 10, Width: 100, Height: 60}); return err })
	after("taller", "2400x1682", resize(1200, 841))
	if len(sizes) == 0 {
		t.Error("no picture after a resize")
	}
	after("agent's picture, taller", "2400x1682", func() error { _, err := p.View(ctx); return err })
	for i := range 8 {
		h, done := 856+41*(i%2), make(chan error)
		go func() { _, err := p.View(ctx); done <- err }()
		time.Sleep(time.Duration(i*12) * time.Millisecond)
		after("resize during a picture", fmt.Sprintf("2834x%d", h*2), func() error { err := resize(1417, h)(); return errors.Join(err, <-done) })
		var inner int
		if err := p.Eval(ctx, "innerHeight", &inner); err != nil || inner != h || len(sizes) == 0 {
			t.Errorf("the page is %d high instead of %d, with %d pictures, %v", inner, h, len(sizes), err)
		}
	}
	after("odd size", "2834x1794", resize(1417, 897))
	if len(sizes) == 0 {
		t.Error("no picture after a resize")
	}
}
