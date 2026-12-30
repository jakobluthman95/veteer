package main

import (
	"net/http"
	"runtime"
	"strings"
)

// ownPagesOnly refuses calls to the app's services from any page that isn't
// the app itself. Previews run a project's code in frames of the same window,
// and Wails answers every frame. A page can leave its referrer out but can't
// set it to another site's, so a call without the app's own is refused.
func ownPagesOnly(next http.Handler) http.Handler {
	own := "wails://localhost"
	if runtime.GOOS == "windows" {
		own = "http://wails.localhost"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/wails/") {
			origin := r.Header.Get("Origin")
			if !strings.HasPrefix(r.Header.Get("Referer"), own+"/") || (origin != "" && origin != own) {
				http.Error(w, "only Dogumentor's own page can do this", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
