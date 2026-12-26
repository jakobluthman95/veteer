package preview

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// InstallTimeout is how long installing an app's packages may take.
const InstallTimeout = 20 * time.Minute

// Install is what has to be installed before an app can be previewed.
type Install struct {
	// App is the app's folder in the repo, or the repo's name.
	App string `json:"app"`
	// Dir is where the command runs.
	Dir     string `json:"dir"`
	Command string `json:"command"`
	// Outdated: packages were installed here, but the lock file changed since.
	Outdated bool `json:"outdated,omitempty"`
	// Running: the install is under way already.
	Running bool `json:"running,omitempty"`
	// Kit: it installs into Dogumentor's own folder, not the project.
	Kit bool `json:"kit,omitempty"`
	// Old: it's for the version from before the change, in Dogumentor's own folder.
	Old bool `json:"old,omitempty"`
	// Packages is how many packages a kit asks for.
	Packages int `json:"packages,omitempty"`

	kit  *Kit
	app  App
	repo string
	lock string
}

// unfinished marks an install that was stopped halfway.
const unfinished = "unfinished"

type packageManager struct{ lock, install string }

var packageManagers = []packageManager{
	{"pnpm-lock.yaml", "pnpm install --frozen-lockfile"},
	{"bun.lock", "bun install --frozen-lockfile"},
	{"bun.lockb", "bun install --frozen-lockfile"},
	{"yarn.lock", "yarn install --frozen-lockfile"},
	{"package-lock.json", "npm ci"},
	{"npm-shrinkwrap.json", "npm ci"},
}

// NeedsInstall returns what to install before app can be previewed, or nil
// when its packages are there.
func NeedsInstall(repo string, app App) *Install {
	in := InstallFor(repo, app)
	if packageDir(app.Dir, string(filepath.Separator), app.Kind) == "" {
		return in
	}
	was, err := os.ReadFile(in.stamp())
	if err != nil || string(was) == lockHash(in.lock) {
		return nil
	}
	in.Outdated = string(was) != unfinished
	return in
}

// InstallFor returns how to install the packages app and the packages it
// uses need.
func InstallFor(repo string, app App) *Install {
	repo = filepath.Clean(repo)
	in := &Install{App: rel(repo, app.Dir), Dir: app.Dir, Command: "npm install --no-package-lock", app: app, repo: repo}
	for dir := app.Dir; ; dir = filepath.Dir(dir) {
		for _, m := range packageManagers {
			if !fileExists(filepath.Join(dir, m.lock)) {
				continue
			}
			in.Dir, in.lock, in.Command = dir, filepath.Join(dir, m.lock), m.install
			if m.lock == "yarn.lock" && fileExists(filepath.Join(dir, ".yarnrc.yml")) {
				in.Command = "yarn install --immutable"
			}
			if r, err := filepath.Rel(dir, app.Dir); err == nil && r != "." && m.lock == "pnpm-lock.yaml" && fileExists(filepath.Join(dir, "pnpm-workspace.yaml")) {
				in.Command = "pnpm --filter " + quote("{./"+filepath.ToSlash(r)+"}...") + " install --frozen-lockfile"
			}
			return in
		}
		if dir == repo || dir == filepath.Dir(dir) {
			break
		}
	}
	return in
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (in *Install) stamp() string {
	return filepath.Join(dir(), "installs", key(in.repo, in.App))
}

func lockHash(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return Hash(string(b))
}

// Installs runs package installs, one at a time per folder.
type Installs struct {
	mu   sync.Mutex
	runs map[string]*installRun
}

type installRun struct {
	command string
	cancel  context.CancelFunc
	done    chan struct{}
	err     error
}

// ErrInstallStopped is returned when the user stops an install.
var ErrInstallStopped = errors.New("the install was stopped")

// NewInstalls makes an empty set of installs.
func NewInstalls() *Installs { return &Installs{runs: map[string]*installRun{}} }

// Running reports whether in is being installed.
func (s *Installs) Running(in *Install) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.runs[in.Dir]
	return r != nil && r.command == in.Command
}

// Run installs in and waits for it, joining an install of the same app
// that's under way. onLine gets each line the package manager prints.
func (s *Installs) Run(in *Install, onLine func(string)) error {
	for {
		s.mu.Lock()
		r := s.runs[in.Dir]
		if r == nil {
			ctx, cancel := context.WithTimeout(context.Background(), InstallTimeout)
			r = &installRun{command: in.Command, cancel: cancel, done: make(chan struct{})}
			s.runs[in.Dir] = r
			s.mu.Unlock()
			r.err = in.run(ctx, onLine)
			cancel()
			s.mu.Lock()
			delete(s.runs, in.Dir)
			s.mu.Unlock()
			close(r.done)
			return r.err
		}
		s.mu.Unlock()
		<-r.done
		if r.command == in.Command {
			return r.err
		}
	}
}

// Stop stops the install in dir.
func (s *Installs) Stop(dir string) {
	s.mu.Lock()
	r := s.runs[dir]
	s.mu.Unlock()
	if r != nil {
		r.cancel()
	}
}

// StopAll stops every install, as the app quits.
func (s *Installs) StopAll() {
	s.mu.Lock()
	var runs []*installRun
	for _, r := range s.runs {
		runs = append(runs, r)
	}
	s.mu.Unlock()
	for _, r := range runs {
		r.cancel()
		select {
		case <-r.done:
		case <-time.After(3 * time.Second):
		}
	}
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

// run runs the command in the user's own shell, so the tokens and wrappers
// set up there apply, with the Node the project asks for.
func (in *Install) run(ctx context.Context, onLine func(string)) error {
	if in.kit != nil {
		return in.runKit(ctx, onLine)
	}
	node, _, err := FindNode(in.app.Dir, in.repo)
	if err != nil {
		return err
	}
	in.mark(unfinished)
	log := &tail{}
	err = in.attempt(ctx, node, log, onLine)
	if err != nil && ctx.Err() == nil {
		// The packages are there now, so they can say they need another Node.
		if better, _, e := FindNode(in.app.Dir, in.repo); e == nil && better != node {
			log = &tail{}
			err = in.attempt(ctx, better, log, onLine)
		}
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("installing the packages took longer than %s, so it was stopped", InstallTimeout)
	case ctx.Err() != nil:
		return ErrInstallStopped
	case err != nil:
		in.mark(lockHash(in.lock))
		return fmt.Errorf("installing the packages failed%s", log.lastLines(12))
	case packageDir(in.app.Dir, string(filepath.Separator), in.app.Kind) == "":
		return fmt.Errorf("the install finished, but %s still isn't installed for %s%s", in.app.Kind, in.App, log.lastLines(12))
	}
	in.mark(lockHash(in.lock))
	return nil
}

func (in *Install) runKit(ctx context.Context, onLine func(string)) error {
	node, _, err := FindKitNode(in.app.Dir, in.repo)
	if err != nil {
		return err
	}
	if err := in.kit.prepare(); err != nil {
		return err
	}
	log := &tail{}
	err = in.attempt(ctx, node, log, onLine)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("installing the packages took longer than %s, so it was stopped", InstallTimeout)
	case ctx.Err() != nil:
		return ErrInstallStopped
	case err != nil:
		return fmt.Errorf("installing the packages failed%s", log.lastLines(12))
	case !in.kit.finish():
		return fmt.Errorf("the install finished, but the preview tools aren't there%s", log.lastLines(12))
	}
	in.mark(in.kit.Dir)
	return nil
}

// npmEnv lets npm read the project's own registries and logins without
// copying them: npm takes a second settings file by its path.
func (in *Install) npmEnv() []string {
	if in.kit == nil {
		return nil
	}
	for d := in.app.Dir; strings.HasPrefix(d, in.repo); d = filepath.Dir(d) {
		if f := filepath.Join(d, ".npmrc"); fileExists(f) {
			return []string{"npm_config_globalconfig=" + f}
		}
		if d == in.repo {
			break
		}
	}
	return nil
}

// attempt runs the command once with node.
func (in *Install) attempt(ctx context.Context, node string, log *tail, onLine func(string)) error {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	script := "cd " + quote(in.Dir) + " && export PATH=" + quote(filepath.Dir(node)) + `":$PATH" && ` + in.Command
	cmd := exec.Command(shell, "-ilc", script)
	cmd.Dir = in.Dir
	cmd.Env = append(os.Environ(), "CI=true", "NO_COLOR=1", "COREPACK_ENABLE_DOWNLOAD_PROMPT=0")
	cmd.Env = append(cmd.Env, in.npmEnv()...)
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	read := make(chan struct{})
	go func() {
		defer close(read)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
		for sc.Scan() {
			line := strings.TrimSpace(ansi.ReplaceAllString(sc.Text(), ""))
			if line == "" {
				continue
			}
			_, _ = log.Write([]byte(line + "\n"))
			if onLine != nil {
				onLine(line)
			}
		}
		_, _ = io.Copy(io.Discard, r)
	}()
	if err := cmd.Start(); err != nil {
		w.Close()
		_, _ = log.Write([]byte(err.Error()))
		return err
	}
	ended := make(chan struct{})
	killed := make(chan struct{})
	go func() {
		defer close(killed)
		select {
		case <-ctx.Done():
			killTree(cmd.Process.Pid)
		case <-ended:
		}
	}()
	err := cmd.Wait()
	close(ended)
	<-killed
	w.Close()
	<-read
	return err
}

func (in *Install) mark(state string) {
	if os.MkdirAll(filepath.Dir(in.stamp()), 0o700) == nil {
		_ = os.WriteFile(in.stamp(), []byte(state), 0o600)
	}
}

// killTree stops a process and everything it started: an interactive shell
// gives its children process groups of their own.
func killTree(pid int) {
	children := map[int][]int{}
	if out, err := exec.Command("ps", "-axo", "pid=,ppid=").Output(); err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			f := strings.Fields(l)
			if len(f) != 2 {
				continue
			}
			p, _ := strconv.Atoi(f[0])
			parent, _ := strconv.Atoi(f[1])
			children[parent] = append(children[parent], p)
		}
	}
	var stop func(int)
	stop = func(p int) {
		if proc, err := os.FindProcess(p); err == nil {
			_ = proc.Kill()
		}
		for _, c := range children[p] {
			stop(c)
		}
	}
	stop(pid)
}
