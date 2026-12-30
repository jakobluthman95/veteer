package main

import (
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// debugRoutes and debugServices are only set in local builds made with the
// dgmdebug tag (make desktop-dev-install); see debug_bridge.go. Release
// builds never have them.
var (
	debugRoutes   func(mux *http.ServeMux)
	debugServices []application.Service

	// inBackground keeps a test copy out of the way: it's never in front, and
	// its window is outside the screen. DGM_BACKGROUND=1 turns it on.
	inBackground    bool
	debugShowBehind func(w *application.WebviewWindow)
	debugSnapshot   func(w *application.WebviewWindow) ([]byte, error)
)
