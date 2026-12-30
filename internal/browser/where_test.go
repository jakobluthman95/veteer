package browser

import (
	"strings"
	"testing"
	"time"
)

func TestOnChange(t *testing.T) {
	p := openTest(t)
	seen := make(chan string, 10)
	p.OnChange(func() {
		at, title, err := p.Where(t.Context())
		if err != nil {
			t.Error(err)
		}
		seen <- at + " " + title
	})
	if err := p.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case at := <-seen:
			if !strings.HasPrefix(at, "http://127.0.0.1") || !strings.HasSuffix(at, " Test") {
				t.Error(at)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nothing changed")
		}
	}
}
