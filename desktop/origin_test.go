package main

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

func TestOwnPagesOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the app has another address on Windows")
	}
	h := ownPagesOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, c := range []struct {
		name, path, referer, origin string
		want                        int
	}{
		{"the app", "/wails/runtime", "wails://localhost/", "", 200},
		{"the app with an origin", "/wails/stream/send", "wails://localhost/", "wails://localhost", 200},
		{"a preview server", "/wails/runtime", "http://127.0.0.1:8765/", "", 403},
		{"a preview without a referrer", "/wails/runtime", "", "", 403},
		{"a page in a sandbox", "/wails/stream/poll", "about:srcdoc", "null", 403},
		{"a similar address", "/wails/runtime", "wails://localhost.example/", "", 403},
		{"another origin", "/wails/runtime", "wails://localhost/", "http://127.0.0.1:8765", 403},
		{"the app's files", "/index.html", "", "", 200},
	} {
		r := httptest.NewRequest("POST", c.path, nil)
		if c.referer != "" {
			r.Header.Set("Referer", c.referer)
		}
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, w.Code, c.want)
		}
	}
}
