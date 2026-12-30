package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/connect"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/settings"
	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/jakobluthman95/dogumentor/internal/terminal"
	"github.com/jakobluthman95/dogumentor/internal/version"
)

// EventTerminalQuit asks the frontend to confirm quitting while programs run.
const EventTerminalQuit = "terminal:quit"

// EventTerminalChanged says that what an agent in a terminal does changed.
const EventTerminalChanged = "terminal:changed"

// EventTerminalStep tells which step an agent in a terminal takes.
const EventTerminalStep = "terminal:step"

// TerminalStep is what EventTerminalStep carries.
type TerminalStep struct {
	ID    string         `json:"id"`
	Doing terminal.Doing `json:"doing"`
}

// EventTerminalOpen asks the frontend to show a terminal, by its ID.
const EventTerminalOpen = "terminal:open"

// TerminalService runs the terminals in the app's Terminal section.
type TerminalService struct {
	dir      string // the docs folder
	env      []string
	sessions *terminal.Sessions
	looks    func() []terminal.Look

	// focused reports whether the user has the app in front, notify sends a
	// desktop notification about a terminal, and askToNotify asks if it may.
	focused     func() bool
	notify      func(id, title, body string)
	askToNotify func()

	quitting atomic.Bool
}

// newTerminalService takes the environment for the shells: the one the app
// was started with, before Dogumentor's own tokens are added to it.
func newTerminalService(env []string) *TerminalService {
	s := &TerminalService{env: env, looks: installedLooks}
	s.sessions = &terminal.Sessions{Dir: processDir, Changed: s.changed, Stepped: s.stepped}
	return s
}

func (s *TerminalService) changed(news *terminal.News) {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventTerminalChanged, "")
	}
	if news == nil || s.notify == nil || s.focused() {
		return
	}
	if st, err := settings.Load(); err != nil || st.Terminal.Quiet {
		return
	}
	title := agents.Label(news.Agent) + " is done"
	if news.State == terminal.Waiting {
		title = agents.Label(news.Agent) + " is waiting for your answer"
	}
	s.notify(news.ID, title, joinLabel(news.Title, filepath.Base(news.Dir)))
}

func (s *TerminalService) stepped(id string, d terminal.Doing) {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventTerminalStep, TerminalStep{id, d})
	}
}

func (s *TerminalService) ServiceShutdown() error {
	s.sessions.CloseAll()
	return nil
}

// List describes the open terminals.
func (s *TerminalService) List() []terminal.Info { return s.sessions.List() }

// Start opens a terminal in dir, or in the home folder. With an agent, it
// starts that in it.
func (s *TerminalService) Start(dir, agent string, cols, rows int) (terminal.Info, error) {
	st, err := settings.Load()
	if err != nil {
		return terminal.Info{}, err
	}
	if dir == "" {
		if dir, err = os.UserHomeDir(); err != nil {
			return terminal.Info{}, err
		}
	}
	command := ""
	if agent != "" {
		if command, err = agentCommand(agent); err != nil {
			return terminal.Info{}, err
		}
	}
	info, err := s.open(st, dir, command, cols, rows)
	if err == nil && agent != "" {
		_, _ = s.change(func(t *settings.Terminal) { t.Last = &settings.TerminalStart{Agent: agent, Dir: dir} })
		if s.askToNotify != nil && !st.Terminal.Quiet {
			go s.askToNotify()
		}
	}
	return info, err
}

func (s *TerminalService) open(st *settings.Settings, dir, command string, cols, rows int) (terminal.Info, error) {
	shell := st.Terminal.Shell
	if shell == "" {
		shell = terminal.DefaultShell()
	}
	return s.sessions.Start(shell, dir, command, terminal.Env(s.env, version.Get()), cols, rows)
}

// startCommand runs a command in a new terminal, which stays open after it.
func (s *TerminalService) startCommand(dir, command string) (terminal.Info, error) {
	st, err := settings.Load()
	if err != nil {
		return terminal.Info{}, err
	}
	info, err := s.open(st, dir, terminal.Kept(command), 120, 32)
	if app := application.Get(); err == nil && app != nil {
		app.Event.Emit(EventTicketStarted, info.ID)
	}
	return info, err
}

func agentCommand(id string) (string, error) {
	a, ok := agents.Find(id)
	if !ok || a.Terminal == nil {
		return "", errors.New("Dogumentor can't start that agent in a terminal")
	}
	exe, _ := dgmCLI()
	return connect.TerminalCommand(a, exe, filepath.Join(setup.ConfigDir(), "terminal"))
}

// Show says which terminal the user is looking at, or "" for none.
func (s *TerminalService) Show(id string) { s.sessions.Show(id) }

// SetQuiet turns notifications about agents in the terminals off or on.
func (s *TerminalService) SetQuiet(quiet bool) (TerminalOptions, error) {
	return s.change(func(t *settings.Terminal) { t.Quiet = quiet })
}

// send types a message for the agent in a terminal, and says how it went.
func (s *TerminalService) send(id, text string, done func(error)) (string, error) {
	how, err := s.sessions.Send(id, text, done)
	if err != nil {
		return "", err
	}
	switch how {
	case terminal.SentQueued:
		return "Queued: the agent gets it when it's done, and you aren't in the middle of a message to it.", nil
	case terminal.SentPlaced:
		return "Put in the agent's terminal. Press Enter there to send it.", nil
	}
	return "Sent to the agent in the terminal.", nil
}

// startWith opens an agent in a terminal and gives it a message as soon as it's
// ready. done hears how that went.
func (s *TerminalService) startWith(dir, agent, text string, done func(error)) (terminal.Info, string, error) {
	info, err := s.Start(dir, agent, 120, 32)
	if err != nil {
		return info, "", err
	}
	if app := application.Get(); app != nil {
		app.Event.Emit(EventTicketStarted, info.ID)
	}
	if info.State == "" || silent(agent) {
		go s.sendWhenStarted(info.ID, text, done)
		return info, "Started " + agents.Label(agent) + ". The request is put in when it's ready, and you press Enter to send it.", nil
	}
	if _, err := s.send(info.ID, text, done); err != nil {
		return info, "", err
	}
	return info, "Started " + agents.Label(agent) + ". It gets the request as soon as it's ready.", nil
}

// silent reports whether an agent doesn't show what it's doing, so nobody can
// tell when it's ready.
func silent(id string) bool {
	a, ok := agents.Find(id)
	return !ok || a.Terminal == nil || a.Terminal.Working == "" && a.Terminal.Hooks == ""
}

// sendWhenStarted puts the request in the terminal of a silent agent, a moment
// after its program shows up.
func (s *TerminalService) sendWhenStarted(id, text string, done func(error)) {
	for range 60 {
		time.Sleep(500 * time.Millisecond)
		open := s.sessions.List()
		i := slices.IndexFunc(open, func(t terminal.Info) bool { return t.ID == id })
		if i < 0 {
			done(terminal.ErrGone)
			return
		}
		if open[i].Agent != "" && open[i].State == "" {
			break
		}
	}
	time.Sleep(3 * time.Second)
	if _, err := s.send(id, text, done); err != nil {
		done(err)
	}
}

// startable reports whether an agent can be started in a terminal.
func startable(id string) error {
	if a, ok := agents.Find(id); !ok || a.Terminal == nil {
		return errors.New("Dogumentor can't start that agent in a terminal")
	}
	return nil
}

// handleReport takes what an agent's hook says about its state.
func (s *TerminalService) handleReport(w http.ResponseWriter, req *http.Request) {
	var r review.TerminalReport
	if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	report := terminal.Report{PID: r.PID, Agent: r.Agent, Session: r.Session, State: terminal.State(r.State)}
	if d := r.Doing; d != nil {
		report.Doing = &terminal.Doing{Kind: d.Kind, File: d.File, Line: d.Line, EndLine: d.EndLine, Text: d.Text, At: r.At}
	}
	s.sessions.Hear(report)
	writeJSON(w, struct{}{})
}

// targets are the agents in the terminals a review can go to. It's typed
// there, so the agent knows it's from the user. Only when it isn't clear what
// the agent does, a session that takes messages itself gets it that way.
func (s *TerminalService) targets(docsDir string) []Target {
	var out []Target
	for _, i := range s.sessions.List() {
		if i.Agent == "" {
			continue
		}
		t := Target{
			ID:       review.TargetTerm + i.ID,
			Label:    agents.Label(i.Agent),
			Detail:   joinLabel(filepath.Base(i.Dir), "in the terminal"),
			Running:  true,
			Terminal: i.ID,
			Dir:      i.Dir,
			session:  i.Session,
		}
		switch i.State {
		case "":
			t.Delivery = "in its terminal, where you press Enter to send it"
		case terminal.Ready:
			t.Delivery = "right away"
		default:
			t.Delivery = "when it's done with what it does now"
		}
		if i.State == "" && i.Session != "" && review.SessionOpen(i.Session) {
			t.ID, t.Delivery = review.TargetSession+i.Session, "right away"
		}
		if ss, ok := review.GetSession(docsDir, i.Session); ok {
			title, used := review.SessionTitle(ss)
			if t.unused = !used; used && title != "" {
				t.Label, t.Detail = title, joinLabel(filepath.Base(i.Dir), agents.Label(i.Agent), "in the terminal")
			}
		}
		out = append(out, t)
	}
	return out
}

// Close ends a terminal and what runs in it.
func (s *TerminalService) Close(id string) error { return s.sessions.Close(id) }

// Running names the programs that quitting would stop.
func (s *TerminalService) Running() []string { return s.sessions.Running() }

// TerminalOptions are the terminal's settings and what there is to pick from.
type TerminalOptions struct {
	Look     *terminal.Look `json:"look"`
	FontSize float64        `json:"fontSize"`
	Shell    string         `json:"shell"`
	Shells   []string       `json:"shells"`
	Home     string         `json:"home"`
	// Agents can be started in a terminal here; Last is the one started last.
	Agents []TerminalAgent         `json:"agents"`
	Last   *settings.TerminalStart `json:"last"`
	Quiet  bool                    `json:"quiet"`
	Still  bool                    `json:"still"`
	// Snippets are the saved prompts.
	Snippets []settings.Snippet `json:"snippets"`
}

// TerminalAgent is an agent with a command on this computer.
type TerminalAgent struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func options(t settings.Terminal) TerminalOptions {
	home, _ := os.UserHomeDir()
	out := TerminalOptions{Look: t.Look, FontSize: t.FontSize, Shell: t.Shell, Shells: terminal.Shells(), Home: home, Quiet: t.Quiet, Still: t.Still, Snippets: snippets(t), Agents: []TerminalAgent{}}
	for _, a := range agents.Terminals() {
		out.Agents = append(out.Agents, TerminalAgent{a.ID, a.Label})
		if t.Last != nil && t.Last.Agent == a.ID {
			if info, err := os.Stat(t.Last.Dir); err == nil && info.IsDir() {
				out.Last = t.Last
			}
		}
	}
	return out
}

// Options gives the settings. The first time, it copies the look of the
// user's own terminal.
func (s *TerminalService) Options() (TerminalOptions, error) {
	st, err := settings.Load()
	if err != nil {
		return TerminalOptions{}, err
	}
	if st.Terminal.Chosen {
		return options(st.Terminal), nil
	}
	look := terminal.Preferred(s.looks())
	return s.change(func(t *settings.Terminal) { t.Look, t.Chosen = look, true })
}

// Looks are the profiles in the user's terminal apps.
func (s *TerminalService) Looks() []terminal.Look { return s.looks() }

// UseLook copies a profile again, or follows the app's theme for "".
func (s *TerminalService) UseLook(id string) (TerminalOptions, error) {
	var look *terminal.Look
	if id != "" {
		looks := s.looks()
		i := slices.IndexFunc(looks, func(l terminal.Look) bool { return l.ID == id })
		if i < 0 {
			return TerminalOptions{}, errors.New("that profile isn't in your terminal app anymore")
		}
		look = &looks[i]
	}
	return s.change(func(t *settings.Terminal) { t.Look, t.Chosen = look, true })
}

// SetFontSize overrides the look's font size; 0 goes back to it.
func (s *TerminalService) SetFontSize(size float64) (TerminalOptions, error) {
	if size != 0 {
		size = min(max(size, 6), 40)
	}
	return s.change(func(t *settings.Terminal) { t.FontSize = size })
}

// SetShell picks the shell for new terminals; "" is the login shell.
func (s *TerminalService) SetShell(path string) (TerminalOptions, error) {
	if path != "" && !slices.Contains(terminal.Shells(), path) {
		return TerminalOptions{}, errors.New(path + " isn't a shell on this computer")
	}
	return s.change(func(t *settings.Terminal) { t.Shell = path })
}

func (s *TerminalService) change(fn func(*settings.Terminal)) (TerminalOptions, error) {
	st, err := settings.Update(func(st *settings.Settings) { fn(&st.Terminal) })
	if err != nil {
		return TerminalOptions{}, err
	}
	return options(st.Terminal), nil
}

// mayQuit reports whether the app can quit. If programs still run in a
// terminal, it asks the user first.
func (s *TerminalService) mayQuit() bool {
	if s.quitting.Load() || len(s.sessions.Running()) == 0 {
		return true
	}
	if app := application.Get(); app != nil {
		go app.Event.Emit(EventTerminalQuit, "")
	}
	return false
}

// QuitAnyway quits the app and stops what runs in the terminals.
func (s *TerminalService) QuitAnyway() {
	s.quitting.Store(true)
	go func() {
		time.Sleep(100 * time.Millisecond)
		if app := application.Get(); app != nil {
			app.Quit()
		}
	}()
}

// The first byte of each message on a terminal's stream.
const (
	streamOutput = 0
	streamEnded  = 1
	streamPast   = 2

	streamInput  = 0
	streamDrawn  = 1
	streamResize = 2
)

// ahead is how much output may wait to be drawn before the program printing
// it has to wait too.
const ahead = 512 << 10

// serve connects one terminal in the page to its session. The page first
// sends the session's ID.
func (s *TerminalService) serve(c *application.StreamConn) {
	defer c.Close()
	id, err := c.Receive()
	if err != nil {
		return
	}
	view, err := s.sessions.Watch(string(id))
	if err != nil {
		_ = c.Send([]byte{streamEnded})
		return
	}
	defer view.Close()

	w := newWindow(ahead)
	go func() {
		defer view.Close()
		defer w.close()
		for {
			msg, err := c.Receive()
			if err != nil {
				return
			}
			s.receive(string(id), msg, w)
		}
	}()

	kind := byte(streamPast)
	for {
		o, ok := view.Next()
		if !ok {
			return
		}
		if len(o.Data) > 0 || kind == streamPast {
			if !w.take(len(o.Data)) || c.Send(append([]byte{kind}, o.Data...)) != nil {
				return
			}
			kind = streamOutput
		}
		if o.Ended {
			_ = c.Send([]byte{streamEnded})
			return
		}
	}
}

func (s *TerminalService) receive(id string, msg []byte, w *window) {
	if len(msg) == 0 {
		return
	}
	body := msg[1:]
	switch msg[0] {
	case streamInput:
		_ = s.sessions.Write(id, body)
	case streamDrawn:
		if len(body) == 4 {
			w.give(int(binary.BigEndian.Uint32(body)))
		}
	case streamResize:
		if len(body) == 4 {
			_ = s.sessions.Resize(id, int(binary.BigEndian.Uint16(body)), int(binary.BigEndian.Uint16(body[2:])))
		}
	}
}

// window counts the bytes sent but not drawn yet.
type window struct {
	mu     sync.Mutex
	more   *sync.Cond
	size   int
	used   int
	closed bool
}

func newWindow(size int) *window {
	w := &window{size: size}
	w.more = sync.NewCond(&w.mu)
	return w
}

// take waits until earlier output is drawn. It returns false once closed.
func (w *window) take(n int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for w.used >= w.size && !w.closed {
		w.more.Wait()
	}
	w.used += n
	return !w.closed
}

func (w *window) give(n int) {
	w.mu.Lock()
	w.used = max(w.used-n, 0)
	w.mu.Unlock()
	w.more.Broadcast()
}

func (w *window) close() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	w.more.Broadcast()
}
