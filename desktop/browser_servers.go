package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/devserver"
	"github.com/jakobluthman95/dogumentor/internal/tickets"
)

// EventBrowserServer says that a dev server the user started answers, or not.
const EventBrowserServer = "browser:server"

const (
	serverLook  = 700 * time.Millisecond
	serverWait  = 5 * time.Minute
	serverPrint = 3 * time.Second
)

// PageServer is a server on this computer with pages to look at.
type PageServer struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	// Folder is where in the project it runs.
	Folder string `json:"folder"`
	// Terminal is the terminal it runs in, if it's one of the app's.
	Terminal string `json:"terminal"`
	// Started: it was started from the browser, so it can be stopped there.
	Started bool `json:"started"`
}

// ServerFolder is a copy of a project: its own folder, or a worktree.
type ServerFolder struct {
	Dir    string `json:"dir"`
	Branch string `json:"branch"`
}

// ServerNews is what EventBrowserServer carries.
type ServerNews struct {
	Terminal string `json:"terminal"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Error    string `json:"error"`
}

type startedServer struct{ name, dir, command string }

// serverState is the part of the browser service for dev servers.
type serverState struct {
	mu      sync.Mutex
	started map[string]startedServer // by terminal
	probe   devserver.Probe
}

func (s *BrowserService) terminals() *TerminalService {
	if s.reviews == nil {
		return nil
	}
	return s.reviews.terminals
}

// found is a listener that gives pages, or is about to.
type found struct {
	devserver.Listener
	devserver.Answer
	terminal string
	address  string
	printed  bool
}

// find looks for servers in one terminal, or in all and everywhere else for "".
func (s *BrowserService) find(ctx context.Context, terminal string) []found {
	var out []found
	shells := map[int]string{}
	if t := s.terminals(); t != nil {
		shells = t.sessions.Shells()
	}
	var tops []int
	for pid := range shells {
		tops = append(tops, pid)
	}
	all := devserver.Listeners(ctx)
	parents := devserver.Parents(ctx)
	home, _ := os.UserHomeDir()
	repos := append(slices.Clone(listedRepos()), tickets.WorktreesDir())
	for _, l := range all {
		f := found{Listener: l, terminal: shells[devserver.Under(parents, l.PID, tops)]}
		if l.PID == os.Getpid() || (terminal != "" && f.terminal != terminal) {
			continue
		}
		if f.terminal == "" && !worksIn(l.Dir, home, repos) {
			continue
		}
		out = append(out, f)
	}
	printed := map[string]map[int]string{}
	for _, f := range out {
		if f.terminal != "" && printed[f.terminal] == nil {
			past, _ := s.terminals().sessions.Past(f.terminal)
			printed[f.terminal] = devserver.Printed(past)
		}
	}
	var asking sync.WaitGroup
	for i := range out {
		f := &out[i]
		f.address, f.printed = printed[f.terminal][f.Port], printed[f.terminal][f.Port] != ""
		asking.Go(func() { f.Answer = s.servers.probe.Ask(ctx, f.Listener, terminal != "") })
	}
	asking.Wait()
	says := map[string]bool{}
	for _, f := range out {
		says[f.terminal] = says[f.terminal] || f.printed && f.Answer != devserver.NoPage
	}
	out = slices.DeleteFunc(out, func(f found) bool {
		// A dev server's other ports, such as the one for reloading, aren't pages to open.
		return f.Answer == devserver.NoPage || f.terminal != "" && says[f.terminal] && !f.printed
	})
	for i := range out {
		if f := &out[i]; f.address == "" {
			scheme := "http"
			if f.Answer == devserver.HTTPS {
				scheme = "https"
			}
			f.address = fmt.Sprintf("%s://localhost:%d/", scheme, f.Port)
		}
	}
	slices.SortFunc(out, func(a, b found) int { return a.Port - b.Port })
	return out
}

// worksIn tells whether a program in dir may be somebody's dev server. Apps
// run in / or in their own folders.
func worksIn(dir, home string, repos []string) bool {
	if slices.ContainsFunc(repos, func(r string) bool { return inside(dir, r) }) {
		return true
	}
	return dir != home && inside(dir, home) && !inside(dir, filepath.Join(home, "Library")) && !strings.Contains(dir, "/.")
}

func inside(path, dir string) bool {
	_, ok := within(dir, path)
	return ok && dir != ""
}

// projectAt names the project that dir is in, and the folder inside it.
func projectAt(dir string) (name, folder string) {
	top := ""
	for _, r := range listedRepos() {
		if inside(dir, r) && len(r) > len(top) {
			top = r
		}
	}
	for d := dir; top == "" && d != filepath.Dir(d); d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			top = d
		}
	}
	if top == "" {
		return filepath.Base(dir), ""
	}
	if folder, _ = filepath.Rel(top, dir); folder == "." {
		folder = ""
	}
	return filepath.Base(top), folder
}

// Servers lists the servers on this computer that give pages.
func (s *BrowserService) Servers() []PageServer {
	ctx, cancel := context.WithTimeout(context.Background(), browserCall)
	defer cancel()
	out := []PageServer{}
	for _, f := range s.find(ctx, "") {
		v := PageServer{Address: f.address, Terminal: f.terminal}
		v.Name, v.Folder = projectAt(f.Dir)
		s.servers.mu.Lock()
		_, v.Started = s.servers.started[f.terminal]
		s.servers.mu.Unlock()
		v.Started = v.Started && !s.terminals().sessions.Finished(f.terminal)
		if !slices.ContainsFunc(out, func(o PageServer) bool { return o.Address == v.Address }) {
			out = append(out, v)
		}
	}
	return out
}

// runningNow tells an agent which servers there are.
func (s *BrowserService) runningNow() string {
	var list []string
	for _, v := range s.Servers() {
		list = append(list, fmt.Sprintf("%s (%s)", v.Address, filepath.Join(v.Name, v.Folder)))
	}
	if len(list) == 0 {
		return " No dev server runs on this computer now. Start the project's own in your shell, in the background, and open it when it's ready."
	}
	return " These run now: " + strings.Join(list, ", ") + "."
}

// ServerFolders lists the copies of a project that a server can run in.
func (s *BrowserService) ServerFolders(root string) ([]ServerFolder, error) {
	if !slices.Contains(listedRepos(), root) {
		return nil, errors.New("pick a project")
	}
	out := []ServerFolder{{Dir: root}}
	if !codereview.IsRepo(root) {
		return out, nil
	}
	out[0].Branch = codereview.Branch(root)
	for _, dir := range codereview.Worktrees(root) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			out = append(out, ServerFolder{Dir: dir, Branch: codereview.Branch(dir)})
		}
	}
	return out, nil
}

// ServerCommands finds the commands in a project that start dev servers.
func (s *BrowserService) ServerCommands(dir string) []devserver.Command {
	return devserver.Commands(dir)
}

// StartServer runs a command that the user chose in a new terminal, and gives
// that terminal. EventBrowserServer tells when the server answers.
func (s *BrowserService) StartServer(root, dir, folder, command string) (string, error) {
	command = strings.TrimSpace(command)
	folders, err := s.ServerFolders(root)
	switch {
	case err != nil:
		return "", err
	case !slices.ContainsFunc(folders, func(f ServerFolder) bool { return f.Dir == dir }):
		return "", errors.New("that folder isn't part of the project anymore")
	case folder != "" && !filepath.IsLocal(folder):
		return "", errors.New("that folder isn't in the project")
	case command == "":
		return "", errors.New("type the command that starts the server")
	case strings.ContainsAny(command, "\n\r"):
		return "", errors.New("the command has to be one line")
	}
	in := startedServer{name: filepath.Base(root), dir: filepath.Join(dir, folder), command: command}
	t := s.terminals()
	s.servers.mu.Lock()
	defer s.servers.mu.Unlock()
	for id, was := range s.servers.started {
		if was == in && !t.sessions.Finished(id) {
			go s.await(id, in)
			return id, nil
		}
	}
	info, err := t.startCommand(in.dir, command)
	if err != nil {
		return "", err
	}
	if s.servers.started == nil {
		s.servers.started = map[string]startedServer{}
	}
	s.servers.started[info.ID] = in
	go s.await(info.ID, in)
	return info.ID, nil
}

// StopServer stops a server that was started from the browser, and closes its
// terminal.
func (s *BrowserService) StopServer(terminal string) error {
	s.servers.mu.Lock()
	_, ok := s.servers.started[terminal]
	delete(s.servers.started, terminal)
	s.servers.mu.Unlock()
	if !ok {
		return errors.New("that server wasn't started here")
	}
	return s.terminals().Close(terminal)
}

func (s *BrowserService) await(id string, in startedServer) {
	news := ServerNews{Terminal: id, Name: in.name}
	address, err := s.answer(id)
	if err != nil {
		news.Error = err.Error()
	}
	news.Address = address
	s.servers.mu.Lock()
	_, still := s.servers.started[id]
	s.servers.mu.Unlock()
	// Without it, the user stopped it.
	if app := application.Get(); app != nil && still {
		b, _ := json.Marshal(news)
		app.Event.Emit(EventBrowserServer, string(b))
	}
}

// answer waits until the server in a terminal gives a page, and gives its address.
func (s *BrowserService) answer(id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), serverWait)
	defer cancel()
	sessions := s.terminals().sessions
	var since time.Time
	for {
		over := sessions.Finished(id)
		list := s.find(ctx, id)
		for _, f := range list {
			if f.printed {
				return f.address, nil
			}
		}
		list = slices.DeleteFunc(list, func(f found) bool { return f.Answer == devserver.Slow })
		if len(list) > 0 {
			// Its own address, once it prints that, is better than a guess.
			if since.IsZero() {
				since = time.Now()
			} else if time.Since(since) > serverPrint {
				return list[0].address, nil
			}
		}
		if over && len(list) == 0 {
			past, err := sessions.Past(id)
			if err != nil {
				return "", errors.New("the terminal was closed")
			}
			return "", errors.New(strings.TrimSpace("the command ended. " + lastLine(past)))
		}
		select {
		case <-ctx.Done():
			return "", errors.New("no page after 5 minutes. Look in its terminal, or type its address")
		case <-time.After(serverLook):
		}
	}
}

// lastLine is the last thing a command printed that says something. After it
// come the new shell's prompt and the like, so an error counts first.
func lastLine(output string) string {
	last := ""
	for line := range strings.Lines(devserver.Plain(output)) {
		line = strings.TrimSpace(line)
		if low := strings.ToLower(line); strings.Contains(low, "error") || strings.Contains(low, "not found") || strings.Contains(low, "missing") || strings.Contains(low, "not yet installed") {
			last = line
		}
	}
	if r := []rune(last); len(r) > 200 {
		last = string(r[:200]) + "…"
	}
	return last
}
