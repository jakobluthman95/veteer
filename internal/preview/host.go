package preview

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

//go:embed host
var hostFiles embed.FS

// StartTimeout is how long a preview host may take to start.
const StartTimeout = 2 * time.Minute

// HostSpec says which app and version a host serves.
type HostSpec struct {
	Repo string
	// Owner is the repo under review, when Repo is its old version.
	Owner   string
	App     App
	Version string // old or new
	// Overlay maps absolute paths to their content in this version, for
	// the old version: every changed file as it was at the merge base.
	Overlay map[string]string
	// OverlayKey changes when the overlay does, so the host restarts.
	OverlayKey string
	Setup      string
	// SetupHome is the checkout that the setup file was written for. Its
	// absolute imports from there are read from Repo instead.
	SetupHome string
	AppName   string
	GlobalCSS string
	// Kit is what a React Native app is built with.
	Kit *Kit
	// Env are the variables the user filled in for the preview. They reach
	// the host through its input, so they're never on disk.
	Env map[string]string
}

// Running is a started host.
type Running struct {
	Port    int            `json:"port"`
	Timings map[string]int `json:"timings"`
	Routes  []string       `json:"routes"`
	Node    string         `json:"node"`
	// Missing are the names of variables the app's config reads, but that
	// aren't set.
	Missing []string `json:"missing"`
}

// StartError is why a host couldn't start, with the names of the variables
// that weren't set.
type StartError struct {
	Message string
	Missing []string
}

func (e *StartError) Error() string { return e.Message }

func texts(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

type proc struct {
	key   string
	repo  string
	ready chan struct{}
	err   error
	run   Running
	stdin io.WriteCloser
	cmd   *exec.Cmd
	log   *tail
}

// Hosts runs the preview hosts of the apps being reviewed.
type Hosts struct {
	mu    sync.Mutex
	procs map[string]*proc
}

// NewHosts makes an empty set of hosts.
func NewHosts() *Hosts { return &Hosts{procs: map[string]*proc{}} }

func slot(spec HostSpec) string { return spec.App.Dir + "\x00" + spec.Version }

func specKey(spec HostSpec) string {
	kit := ""
	if spec.Kit != nil {
		b, _ := json.Marshal(spec.Kit)
		kit = Hash(string(b))
	}
	return slot(spec) + "\x00" + spec.OverlayKey + "\x00" + spec.Setup + "\x00" + kit + "\x00" + envKey(spec.Env)
}

func envKey(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	b, _ := json.Marshal(env)
	return Hash(string(b))
}

// Ensure starts the host for spec, or reuses the running one, and waits
// until it serves pages.
func (h *Hosts) Ensure(ctx context.Context, spec HostSpec) (Running, error) {
	h.mu.Lock()
	p := h.procs[slot(spec)]
	if p != nil && p.key != specKey(spec) {
		h.stopLocked(p)
		p = nil
	}
	if p == nil {
		p = &proc{key: specKey(spec), repo: cmp.Or(spec.Owner, spec.Repo), ready: make(chan struct{}), log: &tail{}}
		h.procs[slot(spec)] = p
		go h.start(p, spec)
	}
	h.mu.Unlock()

	select {
	case <-p.ready:
	case <-ctx.Done():
		return Running{}, ctx.Err()
	}
	if p.err != nil {
		h.mu.Lock()
		if h.procs[slot(spec)] == p {
			delete(h.procs, slot(spec))
		}
		h.mu.Unlock()
		return Running{}, p.err
	}
	return p.run, nil
}

// StopAll stops every host, as the app quits.
func (h *Hosts) StopAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, p := range h.procs {
		h.stopLocked(p)
		delete(h.procs, k)
	}
}

func (h *Hosts) stopLocked(p *proc) {
	for k, q := range h.procs {
		if q == p {
			delete(h.procs, k)
		}
	}
	if p.stdin != nil {
		_ = p.stdin.Close()
	}
	if cmd := p.cmd; cmd != nil && cmd.Process != nil {
		go func() {
			done := make(chan struct{})
			go func() { _ = cmd.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
			}
		}()
	}
}

// StopRepo stops the hosts of every app in repo: the app calls it once no
// preview or accessibility check there needs them.
func (h *Hosts) StopRepo(repo string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.procs {
		if p.repo == repo {
			h.stopLocked(p)
		}
	}
}

func (h *Hosts) start(p *proc, spec HostSpec) {
	fail := func(err error) {
		p.err = err
		close(p.ready)
	}
	dir, err := writeHostFiles()
	if err != nil {
		fail(err)
		return
	}
	find := FindNode
	if spec.Kit != nil {
		find = FindKitNode
	}
	node, version, err := find(spec.App.Dir, spec.Repo)
	if err != nil {
		fail(err)
		return
	}
	cfg, err := os.CreateTemp(dir, "config-*.json")
	if err != nil {
		fail(err)
		return
	}
	defer os.Remove(cfg.Name())
	err = json.NewEncoder(cfg).Encode(map[string]any{
		"repo": spec.Repo, "app": spec.App.Dir, "kind": spec.App.Kind, "configFile": spec.App.ConfigFile,
		"framework": spec.App.Framework, "version": spec.Version, "overlay": spec.Overlay,
		"setup": spec.Setup, "setupHome": spec.SetupHome, "globalCss": spec.GlobalCSS, "appName": spec.AppName, "native": spec.Kit,
	})
	cfg.Close()
	if err != nil {
		fail(err)
		return
	}

	r, w, err := os.Pipe()
	if err != nil {
		fail(err)
		return
	}
	cmd := exec.Command(node, filepath.Join(dir, "host.mjs"), cfg.Name())
	cmd.Dir = spec.App.Dir
	cmd.Env = hostEnv(spec, node)
	cmd.ExtraFiles = []*os.File{w}
	cmd.Stdout = p.log
	cmd.Stderr = p.log
	stdin, err := cmd.StdinPipe()
	if err != nil {
		fail(err)
		return
	}
	if err := cmd.Start(); err != nil {
		w.Close()
		r.Close()
		fail(fmt.Errorf("starting node: %w", err))
		return
	}
	w.Close()
	_ = json.NewEncoder(stdin).Encode(previewEnv(spec.App.Dir, spec.Env))
	h.mu.Lock()
	p.cmd, p.stdin = cmd, stdin
	dropped := h.procs[slot(spec)] != p
	h.mu.Unlock()
	if dropped {
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		r.Close()
		fail(errors.New("the preview server was stopped while starting"))
		return
	}

	msgs := make(chan map[string]any)
	go func() {
		defer close(msgs)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
		for sc.Scan() {
			var m map[string]any
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				msgs <- m
			}
		}
		r.Close()
	}()
	drain := func() {
		go func() {
			for range msgs {
			}
		}()
	}
	timeout := time.After(StartTimeout)
	for {
		select {
		case m, ok := <-msgs:
			if !ok {
				fail(fmt.Errorf("the preview server for %s stopped while starting%s", rel(spec.Repo, spec.App.Dir), p.log.lastLines(12)))
				return
			}
			switch m["type"] {
			case "ready":
				port, _ := m["port"].(float64)
				p.run = Running{Port: int(port), Timings: map[string]int{}, Node: version}
				if t, ok := m["timings"].(map[string]any); ok {
					for k, v := range t {
						if f, ok := v.(float64); ok {
							p.run.Timings[k] = int(f)
						}
					}
				}
				p.run.Routes, p.run.Missing = texts(m["routes"]), texts(m["missing"])
				close(p.ready)
				drain()
				return
			case "error":
				msg, _ := m["message"].(string)
				drain()
				_ = cmd.Process.Kill()
				fail(&StartError{fmt.Sprintf("the preview server for %s couldn't start: %s", rel(spec.Repo, spec.App.Dir), msg), texts(m["missing"])})
				return
			}
		case <-timeout:
			drain()
			_ = cmd.Process.Kill()
			fail(fmt.Errorf("the preview server for %s didn't start within %s%s", rel(spec.Repo, spec.App.Dir), StartTimeout, p.log.lastLines(12)))
			return
		}
	}
}

func rel(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil && r != "." {
		return filepath.ToSlash(r)
	}
	return filepath.Base(p)
}

func hostEnv(spec HostSpec, node string) []string {
	env := []string{}
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "NODE_OPTIONS=") || strings.HasPrefix(e, "NODE_PATH=") || strings.HasPrefix(e, "NODE_ENV=") {
			continue
		}
		if strings.HasPrefix(e, "PATH=") {
			e = "PATH=" + filepath.Dir(node) + string(os.PathListSeparator) + strings.TrimPrefix(e, "PATH=")
		}
		env = append(env, e)
	}
	env = append(env, "NODE_ENV=development")
	if spec.App.Kind == "nuxt" {
		if dir := packageDir(spec.App.Dir, spec.Repo, "nuxt"); dir != "" {
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				env = append(env, "NODE_PATH="+filepath.Dir(real))
			}
		}
	}
	return env
}

// packageDir finds an installed package from dir up to root.
func packageDir(dir, root, name string) string {
	for {
		p := filepath.Join(dir, "node_modules", name)
		if fileExists(filepath.Join(p, "package.json")) {
			return p
		}
		if dir == root || dir == filepath.Dir(dir) {
			return ""
		}
		dir = filepath.Dir(dir)
	}
}

// writeHostFiles puts the embedded host where node can run it, in a
// folder named after its content, so an update never runs old files.
func writeHostFiles() (string, error) {
	sum := sha256.New()
	_ = fs.WalkDir(hostFiles, "host", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := hostFiles.ReadFile(p)
			sum.Write([]byte(p))
			sum.Write(b)
		}
		return nil
	})
	dir := filepath.Join(setup.ConfigDir(), "previews", "host", hex.EncodeToString(sum.Sum(nil))[:12])
	if fileExists(filepath.Join(dir, "host.mjs")) {
		return dir, nil
	}
	err := fs.WalkDir(hostFiles, "host", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out := filepath.Join(dir, strings.TrimPrefix(p, "host"))
		if d.IsDir() {
			return os.MkdirAll(out, 0o700)
		}
		b, err := hostFiles.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o600)
	})
	return dir, err
}

// FindNode picks the Node to run the app in dir with: the one the project
// asks for, or, when the app's installed Nuxt or Vite doesn't run on that
// one, the newest installed Node it does run on.
func FindNode(dir, root string) (string, string, error) {
	tool, needs := toolEngine(dir)
	return nodeFor(dir, root, tool, needs)
}

// FindKitNode picks the Node for a React Native app's previews, which
// Dogumentor's own tools run on.
func FindKitNode(dir, root string) (string, string, error) {
	return nodeFor(dir, root, "the preview tools", kitNode)
}

func nodeFor(dir, root, tool, needs string) (string, string, error) {
	node, version, err := projectNode(dir, root)
	if err != nil {
		return "", "", err
	}
	number := strings.TrimPrefix(strings.Fields(version + " ")[0], "v")
	if needs == "" || satisfies(number, needs) {
		return node, version, nil
	}
	best, bestV := "", ""
	for _, c := range installedNodes() {
		if v := nodeVersionOf(c); satisfies(v, needs) && newerVersion(v, bestV) {
			best, bestV = c, v
		}
	}
	if best == "" {
		return node, fmt.Sprintf("v%s (%s asks for %s, which isn't installed)", number, tool, needs), nil
	}
	return best, fmt.Sprintf("v%s (%s doesn't support v%s, the project's Node here)", bestV, tool, number), nil
}

// toolEngine is the Node range the app's installed Nuxt or Vite asks for.
func toolEngine(dir string) (tool, needs string) {
	for _, t := range [][2]string{{"nuxt", "Nuxt"}, {"vite", "Vite"}} {
		p := packageDir(dir, string(filepath.Separator), t[0])
		if p == "" {
			continue
		}
		var pkg struct {
			Engines struct {
				Node string `json:"node"`
			} `json:"engines"`
		}
		b, err := os.ReadFile(filepath.Join(p, "package.json"))
		if err != nil || json.Unmarshal(b, &pkg) != nil {
			return t[1], ""
		}
		return t[1], pkg.Engines.Node
	}
	return "", ""
}

// satisfies reports whether a version is in an engines range such as
// "^22.12.0 || >=24". Ranges it can't read count as satisfied.
func satisfies(version, needs string) bool {
	v, ok := versionParts(version)
	if !ok {
		return version != ""
	}
	for _, alt := range strings.Split(needs, "||") {
		all := true
		alt = strings.NewReplacer(">= ", ">=", "<= ", "<=", "> ", ">", "< ", "<", "^ ", "^", "~ ", "~").Replace(alt)
		for _, c := range strings.Fields(alt) {
			op := c[:len(c)-len(strings.TrimLeft(c, "^~<>="))]
			w, ok := versionParts(strings.TrimPrefix(c[len(op):], "v"))
			if !ok {
				return true
			}
			d := compareParts(v, w)
			switch op {
			case ">=":
				ok = d >= 0
			case ">":
				ok = d > 0
			case "<":
				ok = d < 0
			case "<=":
				ok = d <= 0
			case "^":
				ok = d >= 0 && v[0] == w[0]
			case "~":
				ok = d >= 0 && v[0] == w[0] && (len(w) < 2 || v[1] == w[1])
			default:
				ok = d == 0
			}
			all = all && ok
		}
		if all {
			return true
		}
	}
	return false
}

// versionParts reads "22.12.0", "22" or "22.x" as its numbers.
func versionParts(s string) ([]int, bool) {
	var out []int
	for _, p := range strings.Split(s, ".") {
		if p == "x" || p == "*" {
			break
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, len(out) > 0
}

// compareParts compares v with w as far as w goes.
func compareParts(v, w []int) int {
	for i := range w {
		if i >= len(v) {
			return -1
		}
		if v[i] != w[i] {
			return v[i] - w[i]
		}
	}
	return 0
}

// installedNodes lists the Nodes that nvm, fnm and Volta installed.
func installedNodes() []string {
	home, _ := os.UserHomeDir()
	var out []string
	for _, pattern := range []string{
		filepath.Join(home, ".nvm", "versions", "node", "v*", "bin", "node"),
		filepath.Join(home, ".local", "share", "fnm", "node-versions", "v*", "installation", "bin", "node"),
		filepath.Join(home, "Library", "Application Support", "fnm", "node-versions", "v*", "installation", "bin", "node"),
		filepath.Join(home, ".volta", "tools", "image", "node", "*", "bin", "node"),
	} {
		m, _ := filepath.Glob(pattern)
		out = append(out, m...)
	}
	return out
}

// projectNode picks the Node the project asks for in .nvmrc or
// .node-version (from nvm, fnm or Volta), or the node on PATH.
func projectNode(dir, root string) (string, string, error) {
	want := ""
	for d := dir; ; d = filepath.Dir(d) {
		for _, n := range []string{".nvmrc", ".node-version"} {
			if b, err := os.ReadFile(filepath.Join(d, n)); err == nil {
				want = strings.TrimPrefix(strings.TrimSpace(string(b)), "v")
				break
			}
		}
		if want != "" || d == root || d == filepath.Dir(d) {
			break
		}
	}
	if want != "" && !strings.Contains(want, "/") {
		best, bestV := "", ""
		for _, c := range installedNodes() {
			v := nodeVersionOf(c)
			if matchesVersion(v, want) && newerVersion(v, bestV) {
				best, bestV = c, v
			}
		}
		if best != "" {
			return best, "v" + bestV, nil
		}
	}
	for _, p := range []string{"node", "/opt/homebrew/bin/node", "/usr/local/bin/node"} {
		if path, err := exec.LookPath(p); err == nil {
			v := ""
			if out, err := exec.Command(path, "--version").Output(); err == nil {
				v = strings.TrimSpace(string(out))
			}
			if want != "" && !matchesVersion(strings.TrimPrefix(v, "v"), want) {
				v += fmt.Sprintf(" (the project asks for %s, which isn't installed)", want)
			}
			return path, v, nil
		}
	}
	return "", "", errors.New("Node.js isn't installed; previews run the project's own build tools with it")
}

func nodeVersionOf(bin string) string {
	for _, part := range strings.Split(filepath.ToSlash(bin), "/") {
		if v := strings.TrimPrefix(part, "v"); len(v) > 0 && v[0] >= '0' && v[0] <= '9' && strings.Count(v, ".") == 2 {
			return v
		}
	}
	return ""
}

func matchesVersion(v, want string) bool {
	if v == "" {
		return false
	}
	if want == "node" || strings.HasPrefix(want, "lts") {
		return true
	}
	return v == want || strings.HasPrefix(v, want+".")
}

func newerVersion(a, b string) bool {
	if b == "" {
		return true
	}
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x > y
		}
	}
	return len(pa) > len(pb)
}

// PageSetupHashes are the pv-s values of a preview's old and new page. They
// change when the setup file does, and the old one also when the old
// version's overlay does, so a stored check result goes out of date then.
func PageSetupHashes(setupCode string, overlay map[string]string) (old, now string) {
	return Hash(setupCode + "\x00" + OverlayKey(overlay)), Hash(setupCode)
}

// OverlayKey identifies an overlay by its files and content.
func OverlayKey(overlay map[string]string) string {
	keys := make([]string, 0, len(overlay))
	for k := range overlay {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	sum := sha256.New()
	for _, k := range keys {
		sum.Write([]byte(k + "\x00" + overlay[k] + "\x00"))
	}
	return hex.EncodeToString(sum.Sum(nil))[:16]
}

// tail keeps the last lines a host printed, for error messages.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if len(t.buf) > 32<<10 {
		t.buf = t.buf[len(t.buf)-16<<10:]
	}
	return len(b), nil
}

func (t *tail) lastLines(n int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return ""
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return ":\n" + strings.Join(lines, "\n")
}
