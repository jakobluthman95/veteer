// Package preview renders changed UI components old and new: built and
// served by the reviewed project's own Vite or Nuxt, by Dogumentor's own
// tools for React Native, or, for plain HTML files, as they are with the
// project's CSS.
package preview

import (
	"context"
	"path/filepath"
	"strings"
)

// Rendered is a file's preview, ready for the preview dialog.
type Rendered struct {
	Targets []TargetView `json:"targets"`
	// StyleNote says where the CSS came from, or why there is none.
	StyleNote string `json:"styleNote"`
	// NoStyles is set when the project uses Tailwind but its CSS couldn't
	// be built, so the preview shows browser defaults.
	NoStyles bool `json:"noStyles"`
	// Routes are the app's page routes, offered for a case's route.
	Routes []string `json:"routes,omitempty"`
	// SetupFile is the app's preview setup file, for editing.
	SetupFile string `json:"setupFile,omitempty"`
	// Install is set, without targets, when the app's packages have to be
	// installed first.
	Install *Install `json:"install,omitempty"`
	// Changed are the packages whose version the change moves, for the old
	// version to run with those of then.
	Changed []DepChange `json:"changed,omitempty"`
	// OldInstall is what the old version needs installed first, and
	// OldProblem why it can't be shown.
	OldInstall *Install `json:"oldInstall,omitempty"`
	OldProblem string   `json:"oldProblem,omitempty"`
	// EnvNames are variables the app's own config reads, or its example env
	// file has: names only.
	EnvNames []string `json:"envNames,omitempty"`
	// Problem is why the app couldn't start, when variables it reads aren't
	// set.
	Problem string `json:"problem,omitempty"`
	// Native is set for a React Native app.
	Native *NativeView `json:"native,omitempty"`
}

// NativeView is what the preview dialog offers for a React Native app.
type NativeView struct {
	App string `json:"app"`
}

// TargetView is one target's two pages ("" when that version has none).
type TargetView struct {
	Name   string   `json:"name"`
	Export string   `json:"export,omitempty"`
	Old    string   `json:"old"`
	New    string   `json:"new"`
	Cases  []string `json:"cases"`
}

// Renderable lists the file types a preview is offered for.
func Renderable(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".vue", ".svelte", ".jsx", ".tsx", ".astro", ".html", ".htm", ".hbs", ".njk", ".erb", ".blade.php", ".twig", ".liquid":
		return true
	}
	return strings.HasSuffix(strings.ToLower(path), ".blade.php")
}

// RenderHTML shows both versions of a plain HTML file with the project's CSS.
func RenderHTML(ctx context.Context, root, path, oldSrc, newSrc string) *Rendered {
	out := &Rendered{}
	old, now := htmlVersion(oldSrc), htmlVersion(newSrc)
	var pages []string
	for _, v := range []*Version{old, now} {
		if v != nil {
			pages = append(pages, v.Markup)
		}
	}
	css := ""
	st, err := FindStyles(root, path)
	switch {
	case err != nil:
		out.StyleNote, out.NoStyles = err.Error(), true
	case st == nil:
		out.StyleNote = "No Tailwind setup found for this file, so only its own CSS is used."
	default:
		css, err = BuildCSS(ctx, root, st, pages)
		if err != nil {
			out.StyleNote, out.NoStyles = err.Error(), true
		} else {
			rel, _ := filepath.Rel(root, st.ConfigDir)
			out.StyleNote = "Styles from Tailwind " + st.Version + " in " + filepath.ToSlash(rel)
			if st.GlobalCSS != "" {
				g, _ := filepath.Rel(root, st.GlobalCSS)
				out.StyleNote += ", with " + filepath.ToSlash(g)
			}
			out.StyleNote += "."
		}
	}
	images := &imageResolver{root: root, file: path}
	withImages := func(v *Version) *Version {
		if v == nil {
			return nil
		}
		return &Version{Markup: images.markup(v.Markup), CSS: images.css(v.CSS)}
	}
	out.Targets = []TargetView{{Name: "Page", Old: Page(withImages(old), css), New: Page(withImages(now), css), Cases: []string{"default"}}}
	return out
}
