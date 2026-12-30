package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type heard struct {
	mu   sync.Mutex
	news []State
}

func (h *heard) changed(n *News) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n != nil {
		h.news = append(h.news, n.State)
	}
}

func (h *heard) states() []State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]State{}, h.news...)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("waited for " + what)
}

func followed(id string, state State) (*Sessions, *session, *heard) {
	h := &heard{}
	s := &Sessions{Changed: h.changed}
	t := &session{id: "1", started: time.Now(), agent: agentState{id: id, state: state, seen: true}}
	s.all = []*session{t}
	return s, t, h
}

func (t *session) stateNow() State { return t.status().State }

func TestTheTitleSaysWhatAnAgentDoes(t *testing.T) {
	s, x, h := followed("claude-code", Starting)
	s.watchTitle(x, []byte("text \x1b]0;✳ New ses"))
	if x.stateNow() != Starting {
		t.Fatal("half a title counted")
	}
	s.watchTitle(x, []byte("sion\a more"))
	if x.stateNow() != Ready {
		t.Fatal("not ready:", x.stateNow())
	}
	s.watchTitle(x, []byte("\x1b]2;◐ Fixing\x1b"))
	s.watchTitle(x, []byte("\\"))
	if x.stateNow() != Working {
		t.Fatal("not working:", x.stateNow())
	}
	s.watchTitle(x, []byte("\x1b]0;✳ Fixing\a"))
	if x.stateNow() != Working {
		t.Fatal("counted as done too early")
	}
	eventually(t, "done", func() bool { return x.stateNow() == Ready })
	eventually(t, "news", func() bool { return len(h.states()) == 1 })
	if !x.status().Unseen {
		t.Fatal("not marked as unseen")
	}
	s.Show("1")
	if x.status().Unseen {
		t.Fatal("still unseen after showing it")
	}
}

func TestAQuestionIsntCountedAsDone(t *testing.T) {
	s, x, h := followed("claude-code", Working)
	s.watchTitle(x, []byte("\x1b]0;✳ Task\a"))
	x.mu.Lock()
	x.agent.reported = time.Now()
	s.become(x, Waiting)
	x.mu.Unlock()
	time.Sleep(settle + 200*time.Millisecond)
	if x.stateNow() != Waiting {
		t.Fatal("the question was lost:", x.stateNow())
	}
	eventually(t, "news", func() bool { return len(h.states()) == 1 })
	if got := h.states(); got[0] != Waiting {
		t.Fatal(got)
	}
	s.typed(x, []byte("\x1b"))
	eventually(t, "ready after Esc", func() bool { return x.stateNow() == Ready })
}

func TestTheUsersDraft(t *testing.T) {
	s, x, _ := followed("claude-code", Ready)
	draft := func() int { x.mu.Lock(); defer x.mu.Unlock(); return x.agent.draft }
	for _, step := range []struct {
		keys string
		want int
	}{{"h", 1}, {"é", 2}, {"\x7f", 1}, {"\x1b[A", 1}, {"\x1b[I", 1}, {"\x1b\r", 1}, {"\r", 0}, {"\x7f", 0}, {"a", 1}, {"\x15", 0}} {
		s.typed(x, []byte(step.keys))
		if draft() != step.want {
			t.Fatalf("after %q: %d, want %d", step.keys, draft(), step.want)
		}
	}
	s.typed(x, []byte("\x1b[200~pasted\x1b[201~"))
	if draft() == 0 {
		t.Fatal("pasted text isn't a draft")
	}
}

func TestPastedText(t *testing.T) {
	if got := string(pasted("one\ntwo\x1b[201~\r", true)); got != "\x1b[200~one\ntwo[201~\x1b[201~" {
		t.Fatalf("%q", got)
	}
	if got := string(pasted("one\ntwo", false)); got != "one two" {
		t.Fatalf("%q", got)
	}
}

const fakeAgent = `#!/bin/sh
printf '\033]0;✳ ready\a'
while read -r line; do
  printf '\033]0;◐ busy\a'; echo "got<$line>"; sleep 1; printf '\033]0;✳ ready\a'
  [ "$line" = quit ] && break
done
printf '\033]0;\a'
`

func startFake(t *testing.T, h *heard) (*Sessions, string, *View) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "fake"), []byte(fakeAgent), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/bin/bash", filepath.Join(bin, "node")); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(bin, "claude")
	if err := os.WriteFile(script, []byte(fakeAgent), 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Sessions{Changed: h.changed}
	t.Cleanup(s.CloseAll)
	i, err := s.Start("/bin/bash", bin, Quote(filepath.Join(bin, "node"))+" "+script, []string{"PATH=/usr/bin:/bin", "HOME=" + bin, "PS1=shell> "}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Watch(i.ID)
	if err != nil {
		t.Fatal(err)
	}
	return s, i.ID, v
}

func TestSendingToAnAgent(t *testing.T) {
	h := &heard{}
	s, id, v := startFake(t, h)
	eventually(t, "ready", func() bool { return s.List()[0].State == Ready })
	sent := make(chan error, 2)
	done := func(err error) { sent <- err }
	if how, err := s.Send(id, "first", done); err != nil || how != SentNow {
		t.Fatal(how, err)
	}
	if how, err := s.Send(id, "quit", done); err != nil || how != SentQueued {
		t.Fatal(how, err)
	}
	until(t, v, "got<first>")
	if got := s.List()[0]; got.State != Working || got.Queued != 1 {
		t.Fatalf("%+v", got)
	}
	until(t, v, "got<quit>")
	for range 2 {
		if err := <-sent; err != nil {
			t.Fatal(err)
		}
	}
	until(t, v, "$ ")
	eventually(t, "the agent to be gone", func() bool { return s.List()[0].Agent == "" })
	if _, err := s.Send(id, "more", done); err != ErrNoAgent {
		t.Fatal(err)
	}
}

func TestAHalfWrittenMessageIsLeftAlone(t *testing.T) {
	s, id, v := startFake(t, &heard{})
	eventually(t, "ready", func() bool { return s.List()[0].State == Ready })
	_ = s.Write(id, []byte("mine"))
	if how, _ := s.Send(id, "yours", func(error) {}); how != SentQueued {
		t.Fatal(how)
	}
	time.Sleep(2 * settle)
	_ = s.Write(id, []byte("\r"))
	if got := until(t, v, "got<yours>"); !strings.Contains(got, "got<mine>") {
		t.Fatalf("%q", got)
	}
}

func TestReportsOnlyCountFromTheTerminalsOwnAgent(t *testing.T) {
	s, id, _ := startFake(t, &heard{})
	eventually(t, "ready", func() bool { return s.List()[0].State == Ready })
	x, _ := s.get(id)
	front, err := x.front()
	if err != nil {
		t.Fatal(err)
	}
	if !s.Hear(Report{PID: front, Agent: "claude-code", Session: "abc", State: Waiting}) {
		t.Fatal("its own report was refused")
	}
	if got := s.List()[0]; got.Session != "abc" || got.State != Waiting {
		t.Fatalf("%+v", got)
	}
	for _, r := range []Report{{PID: front, Agent: "omp"}, {PID: os.Getpid(), Agent: "claude-code"}, {PID: x.cmd.Process.Pid, Agent: "claude-code"}} {
		if s.Hear(r) {
			t.Fatalf("%+v was accepted", r)
		}
	}
}

func TestAReviewShownElsewhereIsntCountedAsDone(t *testing.T) {
	h := &heard{}
	s, id, _ := startFake(t, h)
	eventually(t, "ready", func() bool { return s.List()[0].State == Ready })
	x, _ := s.get(id)
	front, err := x.front()
	if err != nil {
		t.Fatal(err)
	}
	turn := func(states ...State) {
		x.mu.Lock()
		defer x.mu.Unlock()
		for _, state := range states {
			s.become(x, state)
		}
	}
	if s.Quiet(front) {
		t.Fatal("quiet without a turn going on")
	}
	turn(Working)
	if s.Quiet(os.Getpid()) || !s.Quiet(front) {
		t.Fatal("the wrong terminal was made quiet")
	}
	turn(Ready)
	time.Sleep(50 * time.Millisecond)
	if s.List()[0].Unseen || len(h.states()) != 0 {
		t.Fatal("the review counted as done in the terminal")
	}
	turn(Working)
	s.Quiet(front)
	turn(Waiting)
	eventually(t, "the question", func() bool { return len(h.states()) == 1 })
	turn(Working, Ready, Working, Ready)
	eventually(t, "the next turn", func() bool { return len(h.states()) == 2 })
	if got := h.states(); got[0] != Waiting || got[1] != Ready || !s.List()[0].Unseen {
		t.Fatal(got)
	}
}

func TestATurnGoesOnThroughAQuestion(t *testing.T) {
	s, x, _ := followed("claude-code", Ready)
	begins := func(state State) time.Time {
		x.mu.Lock()
		defer x.mu.Unlock()
		time.Sleep(2 * time.Millisecond)
		s.become(x, state)
		return x.agent.since
	}
	start := begins(Working)
	if start.IsZero() || begins(Waiting) != start || begins(Working) != start {
		t.Fatal("a question started a new turn")
	}
	if !begins(Ready).After(start) {
		t.Fatal("the turn didn't end")
	}
}

func TestStepsOfATurn(t *testing.T) {
	s, id, _ := startFake(t, &heard{})
	eventually(t, "ready", func() bool { return s.List()[0].State == Ready })
	x, _ := s.get(id)
	front, err := x.front()
	if err != nil {
		t.Fatal(err)
	}
	told := make(chan Doing, 8)
	s.Stepped = func(_ string, d Doing) { told <- d }
	now := time.Now()
	step := func(file string, at time.Time) {
		if !s.Hear(Report{PID: front, Agent: "claude-code", Doing: &Doing{Kind: "read", File: file, At: at}}) {
			t.Fatal("refused")
		}
	}
	step("/late", now)
	if x.status().Doing != nil {
		t.Fatal("a step counted after the turn")
	}
	s.Hear(Report{PID: front, Agent: "claude-code", State: Working})
	step("/b", now.Add(time.Second))
	step("/a", now)
	if d := x.status().Doing; d == nil || d.File != "/b" {
		t.Fatalf("%+v", d)
	}
	if d := <-told; d.File != "/b" || len(told) != 0 {
		t.Fatalf("%+v", d)
	}
	x.mu.Lock()
	s.become(x, Ready)
	x.mu.Unlock()
	if x.status().Doing != nil {
		t.Fatal("the step outlived the turn")
	}
}
