// Package terminal runs the user's shell in pseudo terminals for the desktop
// app. The app draws them; this package only moves bytes.
package terminal

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

// keep is how much output a session remembers, to draw it again when the
// app's page reloads.
const keep = 1 << 20

const (
	busyRead = 1 << 10
	maxPiece = 128 << 10
)

// Info describes a session for the app's list.
type Info struct {
	ID    string `json:"id"`
	Shell string `json:"shell"`
	Dir   string `json:"dir"`
	// Command is the program running in front of the shell, if any.
	Command string `json:"command"`
	Status
}

// Output is one piece of what a session shows. Ended comes last.
type Output struct {
	Data  []byte
	Ended bool
}

// View receives a session's output. A session has one at a time.
type View struct {
	Out  chan Output
	gone chan struct{}
	once sync.Once
}

// Close stops the view; the session goes on.
func (v *View) Close() { v.once.Do(func() { close(v.gone) }) }

// Gone is closed when the view was closed or another one took over.
func (v *View) Gone() <-chan struct{} { return v.gone }

type session struct {
	id, shell, start string
	started          time.Time
	tty              *os.File
	cmd              *exec.Cmd

	mu    sync.Mutex
	past  []byte
	view  *View
	ended bool

	agent agentState
}

// Sessions are the open terminals.
type Sessions struct {
	// Dir gives a process's current folder, or "".
	Dir func(pid int) string
	// Changed is called when what an agent in a terminal does changes. News
	// is what the user may want to hear about, if anything.
	Changed func(news *News)
	// Stepped is called for each step an agent in a terminal tells about.
	Stepped func(id string, d Doing)

	mu   sync.Mutex
	next int
	all  []*session
}

var (
	ErrGone    = errors.New("this terminal has ended")
	ErrNoAgent = errors.New("no agent runs in this terminal anymore")
)

// Start opens a terminal with a login shell in dir. With a command, the
// shell runs that first, and stays open after it.
func (s *Sessions) Start(shell, dir, command string, env []string, cols, rows int) (Info, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return Info{}, err
	}
	if !info.IsDir() {
		return Info{}, fmt.Errorf("%s isn't a folder", dir)
	}
	path, err := exec.LookPath(shell)
	if err != nil {
		return Info{}, fmt.Errorf("can't start %s: %w", shell, err)
	}
	cmd := exec.Command(path)
	cmd.Args = []string{"-" + filepath.Base(path)}
	if command != "" {
		cmd.Args = append(cmd.Args, "-i", "-c", command+"; exec "+Quote(path)+" -l")
	}
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(env), "SHELL="+path, "PWD="+dir)
	tty, err := pty.StartWithSize(cmd, size(cols, rows))
	if err != nil {
		return Info{}, fmt.Errorf("can't start %s: %w", shell, err)
	}

	s.mu.Lock()
	s.next++
	t := &session{id: strconv.Itoa(s.next), shell: path, start: dir, started: time.Now(), tty: tty, cmd: cmd}
	if a, ok := agents.InTerminal(command); ok {
		t.agent = agentState{id: a.ID, state: Starting, since: time.Now()}
	}
	s.all = append(s.all, t)
	s.mu.Unlock()
	go s.read(t)
	return s.info(t), nil
}

func size(cols, rows int) *pty.Winsize {
	return &pty.Winsize{Cols: uint16(min(max(cols, 2), 1000)), Rows: uint16(min(max(rows, 1), 1000))}
}

func (s *Sessions) read(t *session) {
	for {
		buf := make([]byte, 32<<10)
		n, err := t.tty.Read(buf)
		if n > 0 {
			t.show(buf[:n])
			s.watchTitle(t, buf[:n])
		}
		if err != nil {
			break
		}
	}
	_ = t.cmd.Wait()
	_ = t.tty.Close()

	s.mu.Lock()
	s.all = slices.DeleteFunc(s.all, func(x *session) bool { return x == t })
	s.mu.Unlock()

	t.mu.Lock()
	t.ended = true
	v := t.view
	t.mu.Unlock()
	v.send(Output{Ended: true})
	s.leave(t)
}

func (t *session) show(data []byte) {
	t.mu.Lock()
	t.past = append(t.past, data...)
	if len(t.past) > 2*keep {
		t.past = slices.Clone(t.past[len(t.past)-keep:])
	}
	v := t.view
	t.mu.Unlock()
	v.send(Output{Data: data})
}

// send waits until the view takes the output, so a program that prints faster
// than the app draws is slowed down by its terminal, as anywhere else.
func (v *View) send(o Output) {
	if v == nil {
		return
	}
	select {
	case v.Out <- o:
	case <-v.gone:
	}
}

// Next waits for output. When a program prints a lot, it gathers what comes
// in a moment later too, since the system hands it out in small pieces.
func (v *View) Next() (Output, bool) {
	var o Output
	select {
	case o = <-v.Out:
	case <-v.gone:
		return o, false
	}
	if len(o.Data) >= busyRead {
		time.Sleep(2 * time.Millisecond)
	}
	for !o.Ended && len(o.Data) < maxPiece {
		select {
		case more := <-v.Out:
			o.Data = append(o.Data, more.Data...)
			o.Ended = more.Ended
		default:
			return o, true
		}
	}
	return o, true
}

// Watch shows a session in a new view, starting with its earlier output.
func (s *Sessions) Watch(id string) (*View, error) {
	t, err := s.get(id)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return nil, ErrGone
	}
	if t.view != nil {
		t.view.Close()
	}
	past := t.past
	if len(past) > keep {
		past = past[len(past)-keep:]
	}
	v := &View{Out: make(chan Output, 256), gone: make(chan struct{})}
	v.Out <- Output{Data: slices.Clone(past)}
	t.view = v
	return v, nil
}

func (s *Sessions) get(id string) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.all {
		if t.id == id {
			return t, nil
		}
	}
	return nil, ErrGone
}

// Write sends what the user typed.
func (s *Sessions) Write(id string, data []byte) error {
	t, err := s.get(id)
	if err != nil {
		return err
	}
	if _, err = t.tty.Write(data); err != nil {
		return err
	}
	s.typed(t, data)
	return nil
}

// Resize tells the session how many columns and rows it has.
func (s *Sessions) Resize(id string, cols, rows int) error {
	t, err := s.get(id)
	if err != nil {
		return err
	}
	return pty.Setsize(t.tty, size(cols, rows))
}

// Close ends a session the way closing a terminal window does.
func (s *Sessions) Close(id string) error {
	t, err := s.get(id)
	if err != nil {
		return nil
	}
	t.hangUp()
	return nil
}

// CloseAll ends every session.
func (s *Sessions) CloseAll() {
	s.mu.Lock()
	all := slices.Clone(s.all)
	s.mu.Unlock()
	for _, t := range all {
		t.hangUp()
	}
}

func (t *session) hangUp() {
	t.mu.Lock()
	if t.view != nil {
		t.view.Close()
	}
	t.mu.Unlock()
	pid := t.cmd.Process.Pid
	if front, err := t.front(); err == nil && front != pid {
		_ = syscall.Kill(-front, syscall.SIGHUP)
	}
	_ = syscall.Kill(-pid, syscall.SIGHUP)
	time.AfterFunc(2*time.Second, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if !t.ended {
			_ = t.cmd.Process.Kill()
		}
	})
}

// front is the process group that gets what the user types.
func (t *session) front() (int, error) {
	conn, err := t.tty.SyscallConn()
	if err != nil {
		return 0, err
	}
	var pgrp int
	var ioErr error
	if err := conn.Control(func(fd uintptr) { pgrp, ioErr = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) }); err != nil {
		return 0, err
	}
	return pgrp, ioErr
}

func (s *Sessions) info(t *session) Info {
	out := Info{ID: t.id, Shell: filepath.Base(t.shell), Dir: t.start}
	pid := t.cmd.Process.Pid
	if s.Dir != nil {
		if d := s.Dir(pid); d != "" {
			out.Dir = d
		}
	}
	front, err := t.front()
	args := ""
	if err == nil && front > 0 && front != pid {
		out.Command, args = program(front)
	}
	if err == nil {
		s.recognize(t, args)
	}
	out.Status = t.status()
	return out
}

func program(pid int) (name, args string) {
	ps := func(what string) string {
		b, _ := exec.Command("/bin/ps", "-o", what+"=", "-p", strconv.Itoa(pid)).Output()
		return strings.TrimPrefix(strings.TrimSpace(string(b)), "-")
	}
	if name = ps("comm"); name != "" {
		name = filepath.Base(name)
	}
	return name, ps("args")
}

// Shells gives the ID of each open session by its shell's process.
func (s *Sessions) Shells() map[int]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[int]string{}
	for _, t := range s.all {
		out[t.cmd.Process.Pid] = t.id
	}
	return out
}

// Past is what a session printed lately.
func (s *Sessions) Past(id string) (string, error) {
	t, err := s.get(id)
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.past), nil
}

// Finished reports whether the command that a session started with is over.
func (s *Sessions) Finished(id string) bool {
	t, err := s.get(id)
	if err != nil {
		return true
	}
	// The shell replaces itself with a new one after the command.
	_, args := program(t.cmd.Process.Pid)
	return !strings.Contains(args, " -i -c ")
}

// Kept is a command that Ctrl+C stops without closing the terminal. The
// terminal shows it first.
func Kept(command string) string {
	return `trap : INT; printf '\033[2m$ %s\033[0m\n' ` + Quote(command) + "; eval " + Quote(command) + "; trap - INT"
}

// List describes the open sessions, oldest first.
func (s *Sessions) List() []Info {
	s.mu.Lock()
	all := slices.Clone(s.all)
	s.mu.Unlock()
	out := make([]Info, 0, len(all))
	for _, t := range all {
		out = append(out, s.info(t))
	}
	return out
}

// Running names the programs that closing every session would stop.
func (s *Sessions) Running() []string {
	out := []string{}
	for _, i := range s.List() {
		if i.Command != "" && i.Command != "." {
			out = append(out, i.Command)
		}
	}
	return out
}
