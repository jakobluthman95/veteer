package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/a11y"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	prreview "github.com/jakobluthman95/dogumentor/internal/pr-review"
	"github.com/jakobluthman95/dogumentor/internal/preview"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// PreviewInfo is how a changed file's preview stands.
type PreviewInfo struct {
	// Offered: the file is a UI file.
	Offered bool `json:"offered"`
	// Status is none, ready or skipped (it can't be previewed; Skipped
	// says why).
	Status  string `json:"status"`
	Skipped string `json:"skipped,omitempty"`
}

func isHTML(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".html" || ext == ".htm"
}

// PreviewInfo reports whether a file can be previewed: plain HTML, or a
// component of a Vite, Nuxt or React Native app.
func (s *CodeReviewService) PreviewInfo(root string, f codereview.FileChange) PreviewInfo {
	info := PreviewInfo{Offered: preview.Renderable(f.Path), Status: "none"}
	if !info.Offered || f.Status == "deleted" && !isHTML(f.Path) {
		return info
	}
	if isHTML(f.Path) {
		info.Status = "ready"
		return info
	}
	if _, err := preview.DetectApp(root, f.Path); err != nil {
		info.Status, info.Skipped = "skipped", err.Error()
		return info
	}
	info.Status = "ready"
	return info
}

func (s *CodeReviewService) hostSet() *preview.Hosts {
	s.hostsOnce.Do(func() { s.hosts = preview.NewHosts() })
	return s.hosts
}

// setupFor is an app's preview setup file, and the checkout it belongs to:
// an imported pull request shares its project's.
func setupFor(root string, app preview.App) (file, home string) {
	home = root
	if imp := prreview.ImportedAt(root); imp != nil && imp.Source != "" {
		if rel, err := filepath.Rel(root, app.Dir); err == nil {
			home, app.Dir = imp.Source, filepath.Join(imp.Source, rel)
		}
	}
	return preview.SetupFile(home, app), home
}

func (s *CodeReviewService) installSet() *preview.Installs {
	s.installsOnce.Do(func() { s.installs = preview.NewInstalls() })
	return s.installs
}

// EventPreviewInstall carries a line that a package install printed, as
// JSON with the install's folder.
const EventPreviewInstall = "preview:install"

// InstallPackages installs the packages that the preview of a file needs,
// or those its old version needs, and waits until that's done.
func (s *CodeReviewService) InstallPackages(root, mergeBase string, f codereview.FileChange, old bool) error {
	path := f.Path
	if old {
		tree, err := preview.OldTree(root, mergeBase)
		if err != nil {
			return err
		}
		root, path = tree, cmp.Or(f.OldPath, f.Path)
	}
	app, err := preview.DetectApp(root, path)
	if err != nil {
		return err
	}
	in := preview.InstallFor(root, app)
	if app.Kind == preview.Native {
		if in = preview.NativeKit(root, app, path).NeedsKit(root, app); in == nil {
			return nil
		}
	}
	return s.installSet().Run(in, func(line string) {
		if app := application.Get(); app != nil {
			b, _ := json.Marshal(map[string]string{"dir": in.Dir, "line": line})
			app.Event.Emit(EventPreviewInstall, string(b))
		}
	})
}

// StopInstall stops the package install that runs in dir.
func (s *CodeReviewService) StopInstall(dir string) { s.installSet().Stop(dir) }

// ServiceShutdown stops the preview servers and package installs as the app quits.
func (s *CodeReviewService) ServiceShutdown() error {
	if s.hosts != nil {
		s.hosts.StopAll()
	}
	if s.installs != nil {
		s.installs.StopAll()
	}
	return nil
}

// ClosePreviews stops the preview servers of root's apps. The app calls it
// once no preview or accessibility check in root uses them.
func (s *CodeReviewService) ClosePreviews(root string) {
	if s.hosts != nil {
		s.hosts.StopRepo(root)
	}
}

var overlayExts = map[string]bool{
	".vue": true, ".svelte": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".mts": true, ".cjs": true,
	".css": true, ".scss": true, ".sass": true, ".less": true, ".pcss": true, ".json": true,
}

// oldOverlay is every changed file as it was at the merge base, by its
// absolute path then, so the old version's preview builds from it.
func oldOverlay(root, mergeBase string, changes []codereview.FileChange) map[string]string {
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		real = root
	}
	out := map[string]string{}
	for _, c := range changes {
		if c.Status == "added" || c.Status == "untracked" || c.Binary || !overlayExts[strings.ToLower(filepath.Ext(c.Path))] {
			continue
		}
		old, _, err := codereview.Versions(root, mergeBase, c)
		if err != nil {
			continue
		}
		from := c.Path
		if c.OldPath != "" {
			from = c.OldPath
		}
		out[filepath.Join(real, filepath.FromSlash(from))] = old
	}
	return out
}

// previewSide is what one version of a component is drawn from.
type previewSide struct {
	preview.Side
	kit *preview.Kit
}

func (s *CodeReviewService) needs(v *previewSide) *preview.Install {
	var in *preview.Install
	if v.App.Kind == preview.Native {
		v.kit = preview.NativeKit(v.Root, v.App, v.File)
		in = v.kit.NeedsKit(v.Root, v.App)
	} else {
		in = preview.NeedsInstall(v.Root, v.App)
	}
	if in != nil {
		in.Running = s.installSet().Running(in)
	}
	return in
}

// oldSide is the old version of a component in a checkout of its own, when
// the change moves packages it uses. Otherwise both versions run in root.
func oldSide(root, mergeBase, path string, now preview.Side, changes []codereview.FileChange) (*preview.Side, []preview.DepChange, error) {
	if mergeBase == codereview.SnapshotBase || !slices.ContainsFunc(changes, func(c codereview.FileChange) bool {
		return preview.DependencyFile(c.Path) || preview.DependencyFile(c.OldPath)
	}) {
		return nil, nil, nil
	}
	tree, err := preview.OldTree(root, mergeBase)
	if err != nil {
		return nil, nil, err
	}
	app, err := preview.DetectApp(tree, path)
	if err != nil {
		return nil, nil, err
	}
	old := &preview.Side{Root: tree, App: app, File: path, Setup: now.Setup, SetupHome: now.SetupHome}
	moved := preview.DependencyChanges(*old, now)
	if len(moved) == 0 && app.Kind == now.App.Kind {
		return nil, nil, nil
	}
	return old, moved, nil
}

// RenderPreview builds the old and new version of a changed file with its
// app's own build tools and returns the pages to show. Each version runs
// with its own packages, unless samePackages asks for the new ones in both.
// Plain HTML files are shown as they are. env are the variables the user
// filled in; they're only kept while the preview runs.
func (s *CodeReviewService) RenderPreview(root, mergeBase string, f codereview.FileChange, samePackages bool, env map[string]string) (*preview.Rendered, error) {
	old, now, err := codereview.Versions(root, mergeBase, f)
	if err != nil {
		return nil, err
	}
	if isHTML(f.Path) {
		return preview.RenderHTML(context.Background(), root, f.Path, old, now), nil
	}
	app, err := preview.DetectApp(root, f.Path)
	if err != nil {
		return nil, err
	}
	changes, err := codereview.Changes(root, mergeBase)
	if err != nil {
		return nil, err
	}
	appName, _ := filepath.Rel(root, app.Dir)
	setupFile, setupHome := setupFor(root, app)
	oldPath := cmp.Or(f.OldPath, f.Path)
	newSide := &previewSide{Side: preview.Side{Root: root, App: app, File: f.Path, Setup: setupFile, SetupHome: setupHome}}
	var own *previewSide
	var moved []preview.DepChange
	oldProblem := ""
	if old != "" && !samePackages {
		side, list, err := oldSide(root, mergeBase, oldPath, newSide.Side, changes)
		switch {
		case err != nil:
			oldProblem = err.Error()
		case side != nil:
			own, moved = &previewSide{Side: *side}, list
		}
	}
	if now != "" || own == nil {
		in := s.needs(newSide)
		if in == nil && own != nil && newSide.kit == nil {
			in = preview.StaleInstall(own.Side, newSide.Side)
		}
		if in != nil {
			in.Running = s.installSet().Running(in)
			return &preview.Rendered{Install: in}, nil
		}
	}
	var oldInstall *preview.Install
	if own != nil {
		if oldInstall = s.needs(own); oldInstall != nil {
			oldInstall.Old = true
			oldInstall.App = strings.TrimPrefix(filepath.ToSlash(appName), "./")
			if appName == "." {
				oldInstall.App = filepath.Base(root)
			}
		}
	}
	kit := newSide.kit
	if kit == nil && own != nil {
		kit = own.kit
	}
	specFor := func(v *previewSide) preview.HostSpec {
		spec := preview.HostSpec{Repo: v.Root, Owner: root, App: v.App, Setup: setupFile, SetupHome: setupHome, AppName: filepath.ToSlash(appName), Kit: v.kit, Env: env}
		if v.App.Kind == "vite" {
			spec.GlobalCSS = preview.FindGlobalCSS(v.App.Dir)
		}
		return spec
	}
	ctx, cancel := context.WithTimeout(context.Background(), preview.StartTimeout+10*time.Second)
	defer cancel()
	type result struct {
		run preview.Running
		err error
	}
	start := func(v *previewSide, version string, overlay map[string]string, want bool) chan result {
		ch := make(chan result, 1)
		if !want {
			ch <- result{}
			return ch
		}
		spec := specFor(v)
		spec.Version, spec.Overlay, spec.OverlayKey = version, overlay, preview.OverlayKey(overlay)
		go func() {
			r, err := s.hostSet().Ensure(ctx, spec)
			ch <- result{r, err}
		}()
		return ch
	}
	newCh := start(newSide, "new", nil, now != "")
	var overlay map[string]string
	drawn, oldFramework := newSide, app.Framework
	if own != nil {
		drawn, oldFramework = own, own.App.Framework
	} else {
		overlay = oldOverlay(root, mergeBase, changes)
	}
	oldCh := start(drawn, "old", overlay, old != "" && oldInstall == nil && oldProblem == "")
	newRes, oldRes := <-newCh, <-oldCh
	if newRes.err != nil {
		var start *preview.StartError
		if errors.As(newRes.err, &start) && len(start.Missing) > 0 {
			return &preview.Rendered{Problem: start.Message, EnvNames: start.Missing}, nil
		}
		return nil, newRes.err
	}
	if oldRes.err != nil {
		if now == "" {
			return nil, oldRes.err
		}
		oldProblem = oldRes.err.Error()
	}

	hash := preview.Hash(old + "\x00" + now)
	setupCode, _ := os.ReadFile(setupFile)
	oldSetup, newSetup := preview.PageSetupHashes(string(setupCode), overlay)
	if own != nil {
		oldSetup = preview.Hash(string(setupCode) + "\x00" + own.Root)
	}
	page := func(r preview.Running, path, framework, export, setup string) string {
		q := url.Values{"pv-file": {path}, "pv-framework": {framework}, "pv-export": {export}, "pv-h": {hash}, "pv-s": {setup}}
		return fmt.Sprintf("http://127.0.0.1:%d/?%s", r.Port, q.Encode())
	}
	var exports []preview.Export
	inOld := map[string]bool{}
	if old != "" {
		for _, e := range preview.Exports(oldPath, old, oldFramework) {
			inOld[e.Name] = true
		}
	}
	inNew := map[string]bool{}
	if now != "" {
		exports = preview.Exports(f.Path, now, app.Framework)
		for _, e := range exports {
			inNew[e.Name] = true
		}
	}
	if old != "" {
		for _, e := range preview.Exports(oldPath, old, oldFramework) {
			if !inNew[e.Name] {
				exports = append(exports, e)
			}
		}
	}
	if len(exports) == 0 {
		return nil, fmt.Errorf("%s exports no component to preview", filepath.Base(f.Path))
	}
	var targets []preview.TargetView
	for _, e := range exports {
		t := preview.TargetView{Name: e.Label, Export: e.Name}
		if inOld[e.Name] && oldRes.run.Port != 0 {
			t.Old = page(oldRes.run, oldPath, oldFramework, e.Name, oldSetup)
		}
		if inNew[e.Name] {
			t.New = page(newRes.run, f.Path, app.Framework, e.Name, newSetup)
		}
		for _, c := range preview.LoadCases(root, preview.CasesKey(f.Path, e.Name)) {
			t.Cases = append(t.Cases, c.Name)
		}
		targets = append(targets, t)
	}
	builder, _ := filepath.Rel(root, app.Dir)
	if builder == "." {
		builder = filepath.Base(root)
	}
	tool := map[string]string{"nuxt": "Nuxt", "vite": "Vite"}[app.Kind]
	node := newRes.run.Node
	if node == "" {
		node = oldRes.run.Node
	}
	note := fmt.Sprintf("Built by %s's own %s with Node %s.", filepath.ToSlash(builder), tool, node)
	if kit != nil {
		note = "The web version of the component, drawn by Dogumentor's own tools. Sizes, fonts and shadows can differ a little from a phone."
	}
	names := append([]string{}, newRes.run.Missing...)
	if example, name := preview.ExampleEnv(app.Dir); name != "" {
		note += fmt.Sprintf(" Variables you haven't filled in come from %s.", name)
		names = slices.AppendSeq(names, maps.Keys(example))
	}
	slices.Sort(names)
	routes := newRes.run.Routes
	if len(routes) == 0 {
		routes = oldRes.run.Routes
	}
	out := &preview.Rendered{Targets: targets, StyleNote: note, Routes: routes, SetupFile: setupFile, Changed: moved, OldInstall: oldInstall, OldProblem: oldProblem, EnvNames: slices.Compact(names)}
	if kit != nil {
		out.Native = &preview.NativeView{App: builder}
	}
	return out, nil
}

// PreviewApp names the app a file belongs to, for the values the user filled
// in for it. A pull request's checkout shares them with the user's own.
func (s *CodeReviewService) PreviewApp(root, path string) string {
	app, err := preview.DetectApp(root, path)
	if err != nil {
		return ""
	}
	name, _ := filepath.Rel(root, app.Dir)
	_, home := setupFor(root, app)
	return filepath.ToSlash(filepath.Join(cmp.Or(home, root), name))
}

// PreviewCases returns the saved starting states of a file's preview.
func (s *CodeReviewService) PreviewCases(root, path string) []preview.PreviewCase {
	return preview.LoadCases(root, path)
}

// SavePreviewCases stores the starting states of a file's preview.
func (s *CodeReviewService) SavePreviewCases(root, path string, cases []preview.PreviewCase) error {
	return preview.SaveCases(root, path, cases)
}

// CheckA11y checks the changed lines of a UI file on its code: no preview
// or agent needed. Problems the old version had are marked existing.
func (s *CodeReviewService) CheckA11y(path, old, now string) []a11y.Finding {
	out := a11y.Check(path, old, now)
	if out == nil {
		return []a11y.Finding{}
	}
	return out
}

// A11yRules describes the code checks' rules.
func (s *CodeReviewService) A11yRules() []a11y.Rule { return a11y.Rules }

// OpenPreviewSetup opens an app's preview setup file in the editor.
func (s *CodeReviewService) OpenPreviewSetup(file string) error {
	dir := filepath.Join(setup.ConfigDir(), "previews", "setup") + string(filepath.Separator)
	if !strings.HasPrefix(filepath.Clean(file), dir) || !preview.SetupExists(file) {
		return errors.New("that isn't a preview setup file")
	}
	if code, err := exec.LookPath("code"); err == nil {
		return exec.Command(code, file).Start()
	}
	if err := exec.Command("open", "-t", file).Run(); err != nil {
		return fmt.Errorf("could not open an editor: %w", err)
	}
	return nil
}

// SetupRequest is the message that asks an agent to write an app's preview
// setup file, with the error the preview shows, if any.
func (s *CodeReviewService) SetupRequest(root, path, problem string) (string, error) {
	app, err := preview.DetectApp(root, path)
	if err != nil {
		return "", err
	}
	rel, _ := filepath.Rel(root, app.Dir)
	file, _ := setupFor(root, app)
	var b strings.Builder
	fmt.Fprintf(&b, "Dogumentor previews components of %s on their own, outside the app (the component under review is %s). ", filepath.ToSlash(rel), path)
	fmt.Fprintf(&b, "Edit only this file so they render as they do in the app:\n\n%s\n\n", file)
	if app.Kind == preview.Native {
		b.WriteString("- This is a React Native app, drawn in a browser with react-native-web. The safe area, a navigation container with one screen, gestures and an empty Redux store are there already.\n")
		b.WriteString("- `route` is the route (name and params) the component sees with useRoute().\n")
	}
	if app.Framework == "react" {
		b.WriteString("- `wrap(node)` returns `node` inside the providers the app puts around its root component (see the app's entry file, e.g. src/main.tsx).\n")
	} else {
		b.WriteString("- `install(app)` installs the Vue plugins the app's entry file installs (router, i18n, stores…).\n")
	}
	if app.Kind != preview.Native {
		b.WriteString("- `container` is the classes of the element the component sits in, if the app's pages give it a width or padding.\n")
	}
	b.WriteString("- For a custom theme system, export `setTheme(theme)` to handle \"light\", \"dark\", or `null` to restore the app default.\n")
	b.WriteString("- Import from the app with its own aliases or absolute paths. Don't change any file in the repository.\n")
	b.WriteString("Dogumentor reloads the preview when the file is saved.")
	if problem = strings.TrimSpace(problem); problem != "" {
		fmt.Fprintf(&b, "\n\nWhat's wrong in the preview now:\n\n%s", problem)
	}
	return b.String(), nil
}

// RequestSetupFile sends the setup request to an agent: a session or Orca.
func (s *CodeReviewService) RequestSetupFile(root, path, problem, target string) (string, error) {
	text, err := s.SetupRequest(root, path, problem)
	if err != nil {
		return "", err
	}
	if handle, ok := strings.CutPrefix(target, review.TargetOrca); ok {
		if err := review.OrcaSend(context.Background(), handle, text); err != nil {
			return "", fmt.Errorf("orca couldn't deliver it: %w", err)
		}
		return "Asked the agent in Orca to write the setup file.", nil
	}
	if tid, ok := strings.CutPrefix(target, review.TargetTerm); ok {
		return s.reviews.sendToTerminal(tid, text, func(error) {})
	}
	if sid, ok := strings.CutPrefix(target, review.TargetSession); ok {
		if !review.SessionOpen(sid) {
			return "", errors.New("that session isn't running; copy the request and paste it into an agent instead")
		}
		if err := review.SessionSend(context.Background(), sid, text); err != nil {
			return "", err
		}
		return "Asked the session to write the setup file. The preview reloads when it's saved.", nil
	}
	return "", errors.New("pick a running session or an agent in Orca, or copy the request")
}
