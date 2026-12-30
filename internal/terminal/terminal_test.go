package terminal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func start(t *testing.T, s *Sessions, env ...string) (Info, *View) {
	t.Helper()
	t.Cleanup(s.CloseAll)
	i, err := s.Start("/bin/sh", t.TempDir(), "", append([]string{"PATH=/usr/bin:/bin", "PS1=ready> "}, env...), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Watch(i.ID)
	if err != nil {
		t.Fatal(err)
	}
	return i, v
}

func until(t *testing.T, v *View, want string) string {
	t.Helper()
	var got strings.Builder
	deadline := time.After(10 * time.Second)
	for !strings.Contains(got.String(), want) {
		select {
		case o := <-v.Out:
			got.Write(o.Data)
			if o.Ended {
				t.Fatalf("ended while waiting for %q; got %q", want, got.String())
			}
		case <-deadline:
			t.Fatalf("waited for %q; got %q", want, got.String())
		}
	}
	return got.String()
}

func TestTypingAndResizing(t *testing.T) {
	s := &Sessions{}
	i, v := start(t, s)
	if err := s.Resize(i.ID, 101, 33); err != nil {
		t.Fatal(err)
	}
	if err := s.Write(i.ID, []byte("stty size; echo a$((20+3))b\n")); err != nil {
		t.Fatal(err)
	}
	if got := until(t, v, "a23b"); !strings.Contains(got, "33 101") {
		t.Fatalf("the size didn't arrive: %q", got)
	}
}

func TestANewViewGetsEarlierOutput(t *testing.T) {
	s := &Sessions{}
	i, v := start(t, s)
	_ = s.Write(i.ID, []byte("echo a$((20+3))b\n"))
	until(t, v, "a23b")
	again, err := s.Watch(i.ID)
	if err != nil {
		t.Fatal(err)
	}
	until(t, again, "a23b")
	select {
	case <-v.Gone():
	default:
		t.Fatal("the first view is still open")
	}
}

func TestRunningAndClosing(t *testing.T) {
	s := &Sessions{}
	i, v := start(t, s)
	_ = s.Write(i.ID, []byte("set -m; echo a$((20+3))b; sleep 60\n"))
	until(t, v, "a23b")
	for end := time.Now().Add(5 * time.Second); !slices.Equal(s.Running(), []string{"sleep"}); {
		if time.Now().After(end) {
			t.Fatalf("running: %v", s.Running())
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = s.Close(i.ID)
	for end := time.Now().Add(5 * time.Second); len(s.List()) > 0; {
		if time.Now().After(end) {
			t.Fatal("still listed after closing")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := s.Write(i.ID, []byte("x")); err != ErrGone {
		t.Fatalf("writing after closing: %v", err)
	}
}

func TestEnding(t *testing.T) {
	s := &Sessions{}
	i, v := start(t, s)
	_ = s.Write(i.ID, []byte("exit 3\n"))
	deadline := time.After(10 * time.Second)
	for {
		select {
		case o := <-v.Out:
			if o.Ended {
				return
			}
		case <-deadline:
			t.Fatal("no end")
		}
	}
}

func TestOutputIsGathered(t *testing.T) {
	v := &View{Out: make(chan Output, 4), gone: make(chan struct{})}
	v.Out <- Output{Data: []byte("a")}
	v.Out <- Output{Data: []byte("b")}
	v.Out <- Output{Ended: true}
	if o, ok := v.Next(); !ok || string(o.Data) != "ab" || !o.Ended {
		t.Fatalf("got %+v %v", o, ok)
	}
	v.Close()
	if _, ok := v.Next(); ok {
		t.Fatal("went on after closing")
	}
}

func TestStartNeedsAFolder(t *testing.T) {
	s := &Sessions{}
	f := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(f, nil, 0o600)
	for _, dir := range []string{f, f + "-missing"} {
		if _, err := s.Start("/bin/sh", dir, "", nil, 80, 24); err == nil {
			t.Errorf("started in %s", dir)
		}
	}
}

func TestEnv(t *testing.T) {
	got := Env([]string{"HOME=/h", "TERM=dumb", "TERM_PROGRAM=Other", "ITERM_PROFILE=x", "LC_TERMINAL=y"}, "1.2.3")
	want := []string{"HOME=/h", "LANG=en_US.UTF-8", "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=Dogumentor", "TERM_PROGRAM_VERSION=1.2.3"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	if got := Env([]string{"LANG=sv_SE.UTF-8"}, ""); got[0] != "LANG=sv_SE.UTF-8" || slices.Contains(got, "LANG=en_US.UTF-8") {
		t.Fatalf("locale replaced: %v", got)
	}
}
