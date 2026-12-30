package terminal

import (
	"bytes"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

// State is what an agent in a terminal is doing.
type State string

const (
	Starting State = "starting"
	Working  State = "working"
	Waiting  State = "waiting" // it asks the user something
	Ready    State = "ready"   // it's the user's turn
)

// Status describes the agent in a terminal.
type Status struct {
	Agent string `json:"agent"`
	Label string `json:"label"`
	// Session is the agent's own ID for the conversation, once it told us.
	Session string `json:"session"`
	State   State  `json:"state"`
	// Unseen says it finished, or asked something, while the user wasn't
	// looking at it.
	Unseen bool `json:"unseen"`
	// Queued is how many messages wait until the agent can take them.
	Queued int `json:"queued"`
	// Since is when this turn, or the wait for the next one, began.
	Since time.Time `json:"since"`
	// Doing is the last step of this turn, for agents that tell.
	Doing *Doing `json:"doing"`
}

// Doing is one step an agent takes, such as reading a file. File is a full
// path; steps that aren't about a file say in Text what they are.
type Doing struct {
	Kind    string    `json:"kind"`
	File    string    `json:"file"`
	Line    int       `json:"line"`
	EndLine int       `json:"endLine"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
}

// News is a finished turn or a question the user hasn't seen.
type News struct {
	ID    string
	Dir   string
	Agent string
	State State
	// Title is the window title, without the character for the state.
	Title string
}

// Report is what an agent's hook tells about itself. PID is the hook's own
// process, which shows the terminal it runs in.
type Report struct {
	PID     int
	Agent   string
	Session string
	State   State
	Doing   *Doing
}

const (
	// settle is how long an agent must look ready before it counts as done:
	// its title says ready for a moment just before it asks something, too.
	settle = 600 * time.Millisecond
	// trust is how long a report from a hook outweighs an older title.
	trust = 1500 * time.Millisecond
	// startup is how long the shell may take to start an agent.
	startup = 20 * time.Second
	// submit is the pause between pasting a message and pressing Enter.
	submit = 200 * time.Millisecond
)

type message struct {
	text string
	done func(error)
}

type agentState struct {
	id, session string
	state, mark State
	reported    time.Time
	since       time.Time
	turn        int
	shown       bool
	seen        bool
	guessed     bool // working only because it was sent a message
	unseen      bool
	quiet       bool // the app shows elsewhere what this turn led to
	doing       *Doing

	tail  []byte
	title string
	paste bool

	draft   int
	queue   []message
	sending bool
}

func (t *session) status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	a := &t.agent
	label := ""
	if a.id != "" {
		label = agents.Label(a.id)
	}
	return Status{Agent: a.id, Label: label, Session: a.session, State: a.state, Unseen: a.unseen, Queued: len(a.queue), Since: a.since, Doing: a.doing}
}

func (s *Sessions) changed(news *News) {
	if s.Changed != nil {
		go s.Changed(news)
	}
}

// become changes the state. The caller holds t.mu.
func (s *Sessions) become(t *session, state State) {
	a := &t.agent
	if a.state == state {
		return
	}
	was := a.state
	a.state = state
	a.turn++
	if state == Ready {
		a.doing = nil
	}
	if inTurn := was == Working || was == Waiting; !inTurn || state != Working && state != Waiting {
		a.since = time.Now()
	}
	var news *News
	switch {
	case state == Working:
		a.unseen = false
	case state == Waiting, state == Ready && was == Working && !a.guessed:
		if !a.shown && !(a.quiet && state == Ready) {
			a.unseen = true
			news = &News{ID: t.id, Dir: t.start, Agent: a.id, State: state, Title: plainTitle(a.id, a.title)}
		}
	}
	s.changed(news)
	if state == Ready {
		a.quiet = false
		s.sendSoon(t)
	}
}

// later changes the state after a moment, if nothing else happened and the
// agent still shows that state by then.
func (s *Sessions) later(t *session, d time.Duration, state State) {
	turn := t.agent.turn
	time.AfterFunc(d, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if a := &t.agent; a.turn == turn && a.mark == state {
			s.become(t, state)
		}
	})
}

// marked handles the state an agent shows in its title.
func (s *Sessions) marked(t *session, mark State) {
	a := &t.agent
	was := a.mark
	a.mark = mark
	a.guessed = a.guessed && mark != Working
	switch mark {
	case Waiting:
		s.become(t, Waiting)
	case Working:
		if wait := trust - time.Since(a.reported); wait > 0 && a.state != Starting {
			s.later(t, wait, Working)
			return
		}
		s.become(t, Working)
	case Ready:
		switch a.state {
		case Working:
			s.later(t, settle, Ready)
		case Waiting:
			if was == Waiting {
				s.later(t, settle, Ready)
			}
		default:
			s.become(t, Ready)
		}
	}
}

// Hear takes a report from an agent's hook. It returns false when the agent
// doesn't run in one of the terminals.
func (s *Sessions) Hear(r Report) bool {
	t := s.holding(r.PID, r.Agent)
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	a := &t.agent
	if a.id != r.Agent {
		s.meet(t, r.Agent)
	}
	a.seen = true
	a.guessed = a.guessed && r.State == ""
	if r.Session != "" && r.Session != a.session {
		a.session = r.Session
		s.changed(nil)
	}
	switch r.State {
	case Working:
		a.reported = time.Time{}
		if !titled(a.id) {
			a.mark = Working
		}
		s.become(t, Working)
		s.later(t, 2*trust, Ready)
	case Waiting:
		a.reported = time.Now()
		if a.state == Waiting {
			a.turn++
		}
		s.become(t, Waiting)
	case Ready:
		a.reported = time.Now()
		a.mark = Ready
		if a.state == Working {
			s.later(t, settle, Ready)
		} else {
			s.become(t, Ready)
		}
	}
	if d := r.Doing; d != nil && a.state != Ready && (a.doing == nil || !d.At.Before(a.doing.At)) {
		a.doing = d
		if s.Stepped != nil {
			go s.Stepped(t.id, *d)
		}
	}
	return true
}

// Quiet keeps the agent that started the process from counting as done when
// its turn ends, because the app shows the result elsewhere. A question it
// asks still counts.
func (s *Sessions) Quiet(pid int) bool {
	t := s.holding(pid, "")
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	a := &t.agent
	a.quiet = a.state == Working || a.state == Waiting
	return a.quiet
}

// holding finds the terminal whose agent started the process; agent "" is
// any. An agent that another agent runs isn't the terminal's own.
func (s *Sessions) holding(pid int, agent string) *session {
	b, err := exec.Command("/bin/ps", "-axo", "pid=,ppid=,args=").Output()
	if err != nil {
		return nil
	}
	type proc struct {
		parent int
		args   string
	}
	procs := map[int]proc{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		id, _ := strconv.Atoi(f[0])
		parent, _ := strconv.Atoi(f[1])
		procs[id] = proc{parent, strings.Join(f[2:min(4, len(f))], " ")}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := 0
	for range 40 {
		p, ok := procs[pid]
		if !ok || pid <= 1 {
			return nil
		}
		for _, t := range s.all {
			if t.cmd.Process.Pid == pid {
				if found != 1 {
					return nil
				}
				return t
			}
		}
		if a, ok := agents.InTerminal(p.args); ok {
			if found++; agent != "" && a.ID != agent {
				return nil
			}
		}
		pid = p.parent
	}
	return nil
}

// recognize notices an agent the user started or left, from the command
// line of the program in front.
func (s *Sessions) recognize(t *session, args string) {
	found, ok := agents.InTerminal(args)
	t.mu.Lock()
	defer t.mu.Unlock()
	a := &t.agent
	switch {
	case ok && a.id != found.ID:
		s.meet(t, found.ID)
	case ok:
		a.seen = true
		if a.state == Starting && !titled(a.id) && found.Terminal.Hooks == "" {
			s.become(t, "")
		}
	case a.id != "" && (a.seen || time.Since(t.started) > startup):
		s.part(t)
	}
}

// titled reports whether the agent shows its state in the window title.
func titled(id string) bool {
	a, ok := agents.Find(id)
	return ok && a.Terminal != nil && a.Terminal.Working != ""
}

// meet starts following an agent. The caller holds t.mu.
func (s *Sessions) meet(t *session, id string) {
	a := &t.agent
	s.drop(a)
	*a = agentState{id: id, seen: true, shown: a.shown, tail: a.tail, title: a.title, paste: a.paste, turn: a.turn + 1, since: time.Now()}
	if mark := markOf(id, a.title); mark != "" {
		s.marked(t, mark)
	}
	s.changed(nil)
}

// part stops following an agent that ended. The caller holds t.mu.
func (s *Sessions) part(t *session) {
	a := &t.agent
	s.drop(a)
	*a = agentState{shown: a.shown, turn: a.turn + 1}
	s.changed(nil)
}

func (s *Sessions) leave(t *session) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s.part(t)
}

func (s *Sessions) drop(a *agentState) {
	for _, m := range a.queue {
		go m.done(ErrGone)
	}
	a.queue = nil
}

// Show says which terminal the user is looking at, or "" for none.
func (s *Sessions) Show(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.all {
		t.mu.Lock()
		a := &t.agent
		if a.shown = t.id == id; a.shown && a.unseen {
			a.unseen = false
			s.changed(nil)
		}
		t.mu.Unlock()
	}
}

func markOf(id, title string) State {
	a, ok := agents.Find(id)
	r, _ := utf8.DecodeRuneInString(title)
	if !ok || a.Terminal == nil || title == "" {
		return ""
	}
	switch {
	case strings.ContainsRune(a.Terminal.Working, r):
		return Working
	case strings.ContainsRune(a.Terminal.Ready, r):
		return Ready
	case strings.ContainsRune(a.Terminal.Waiting, r):
		return Waiting
	}
	return ""
}

func plainTitle(id, title string) string {
	if markOf(id, title) != "" {
		_, n := utf8.DecodeRuneInString(title)
		title = title[n:]
	}
	return strings.TrimSpace(title)
}

const maxTitle = 4 << 10

// watchTitle reads window titles and the paste mode from what a program
// prints. A sequence can be split over two pieces of output.
func (s *Sessions) watchTitle(t *session, data []byte) {
	t.mu.Lock()
	a := &t.agent
	if len(a.tail) == 0 && bytes.IndexByte(data, 0x1b) < 0 {
		t.mu.Unlock()
		return
	}
	buf := append(a.tail, data...)
	a.tail = nil
	title, found := "", false
	for {
		i := bytes.IndexByte(buf, 0x1b)
		if i < 0 {
			break
		}
		buf = buf[i:]
		if on := []byte("\x1b[?2004h"); bytes.HasPrefix(buf, on) {
			a.paste = true
		} else if bytes.HasPrefix(buf, []byte("\x1b[?2004l")) {
			a.paste = false
		} else if len(buf) < len(on) && (bytes.HasPrefix(on, buf) || bytes.HasPrefix([]byte("\x1b[?2004l"), buf)) {
			a.tail = bytes.Clone(buf)
			break
		}
		if len(buf) > 1 && buf[1] == ']' {
			end := bytes.IndexAny(buf[2:], "\a\x1b")
			if end < 0 || end == len(buf)-3 && buf[len(buf)-1] == 0x1b {
				if len(buf) < maxTitle {
					a.tail = bytes.Clone(buf)
				}
				break
			}
			if kind, text, ok := bytes.Cut(buf[2:2+end], []byte(";")); ok && (string(kind) == "0" || string(kind) == "2") {
				title, found = string(text), true
			}
			buf = buf[2+end:]
			if buf[0] == '\a' {
				buf = buf[1:]
			}
			continue
		}
		buf = buf[1:]
	}
	if !found || title == a.title {
		t.mu.Unlock()
		return
	}
	a.title = title
	mark := markOf(a.id, title)
	if mark != "" && mark != a.mark {
		s.marked(t, mark)
	}
	look := a.id == "" && anyMark(title) || a.id != "" && title == ""
	t.mu.Unlock()
	if look {
		go s.info(t)
	}
}

func anyMark(title string) bool {
	for _, a := range agents.All() {
		if markOf(a.ID, title) != "" {
			return true
		}
	}
	return false
}

// typed follows what the user types: whether a message is half written, and
// whether a question got an answer.
func (s *Sessions) typed(t *session, data []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	a := &t.agent
	if a.id == "" {
		return
	}
	text := string(data)
	answer := false
	switch {
	case text == "\r", text == "\x03", text == "\x15":
		a.draft = 0
		answer = true
	case text == "\x1b":
		answer = true
	case text == "\x7f":
		a.draft = max(a.draft-1, 0)
	case strings.HasPrefix(text, "\x1b[200~"):
		a.draft += utf8.RuneCountInString(text)
	case strings.HasPrefix(text, "\x1b"):
	default:
		for _, r := range text {
			if unicode.IsPrint(r) {
				a.draft++
			}
		}
		answer = len(text) == 1
	}
	if a.state == Waiting && answer {
		s.later(t, trust, Ready)
	}
	if a.draft == 0 {
		s.sendSoon(t)
	}
}

// Sent is how a message reached an agent.
type Sent string

const (
	SentNow    Sent = "now"
	SentQueued Sent = "queued" // it goes when the agent is ready
	SentPlaced Sent = "placed" // typed in, for the user to press Enter
)

// Send types a message for the agent in a terminal. It waits while the agent
// is busy or the user is writing to it; done hears how it went. When the
// agent doesn't show what it's doing, the text is only put in.
func (s *Sessions) Send(id, text string, done func(error)) (Sent, error) {
	t, err := s.get(id)
	if err != nil {
		return "", err
	}
	s.info(t)
	t.mu.Lock()
	a := &t.agent
	if a.id == "" {
		t.mu.Unlock()
		return "", ErrNoAgent
	}
	if a.state == "" {
		a.draft += len(text)
		data := pasted(text, a.paste)
		t.mu.Unlock()
		if _, err := t.tty.Write(data); err != nil {
			return "", err
		}
		go done(nil)
		return SentPlaced, nil
	}
	defer t.mu.Unlock()
	a.queue = append(a.queue, message{text, done})
	s.changed(nil)
	if a.state == Ready && a.draft == 0 && len(a.queue) == 1 {
		s.sendSoon(t)
		return SentNow, nil
	}
	return SentQueued, nil
}

// pasted is text the way a terminal pastes it, so its lines don't count as
// pressing Enter.
func pasted(text string, bracketed bool) []byte {
	text = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || unicode.IsPrint(r) {
			return r
		}
		return -1
	}, text)
	if bracketed {
		return []byte("\x1b[200~" + text + "\x1b[201~")
	}
	return []byte(strings.Join(strings.Fields(text), " "))
}

// sendSoon sends the first message in the queue once the agent has been
// ready for a moment. The caller holds t.mu.
func (s *Sessions) sendSoon(t *session) {
	a := &t.agent
	if len(a.queue) == 0 || a.sending || a.state != Ready || a.draft > 0 {
		return
	}
	a.sending = true
	turn := a.turn
	time.AfterFunc(settle, func() {
		t.mu.Lock()
		a := &t.agent
		if a.turn != turn || len(a.queue) == 0 || a.state != Ready || a.draft > 0 {
			a.sending = false
			s.sendSoon(t)
			t.mu.Unlock()
			return
		}
		m := a.queue[0]
		a.queue = a.queue[1:]
		data := pasted(m.text, a.paste)
		t.mu.Unlock()

		_, err := t.tty.Write(data)
		if err == nil {
			time.Sleep(submit)
			_, err = t.tty.Write([]byte("\r"))
		}
		go m.done(err)

		t.mu.Lock()
		defer t.mu.Unlock()
		if a.sending = false; a.state == Ready && a.turn == turn {
			s.become(t, Working)
			a.guessed = true
			s.later(t, 2*trust, Ready)
		}
		s.changed(nil)
	})
}

// Quote quotes a word for the shell.
func Quote(word string) string { return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'" }
