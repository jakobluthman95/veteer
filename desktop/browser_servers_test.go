package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/settings"
)

func serverService(t *testing.T) (*BrowserService, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ZDOTDIR", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := settings.Update(func(st *settings.Settings) { st.Repos, st.Terminal.Shell = []string{root}, "/bin/sh" }); err != nil {
		t.Fatal(err)
	}
	terminals := newTerminalService(os.Environ())
	t.Cleanup(func() { _ = terminals.ServiceShutdown() })
	return newBrowserService(&ReviewService{terminals: terminals}), root
}

func TestWorksIn(t *testing.T) {
	repos := []string{"/srv/shop", "/home/me/.config/worktrees"}
	for dir, want := range map[string]bool{
		"/srv/shop": true, "/srv/shop/app": true, "/srv/shopping": false, "/": false, "": false, "/home/me": false, "/home/me/code/a": true,
		"/home/me/Library/App": false, "/home/me/.cache/x": false, "/home/me/.config/worktrees/a": true,
	} {
		if worksIn(dir, "/home/me", repos) != want {
			t.Errorf("worksIn(%q) = %v", dir, !want)
		}
	}
}

func TestStartServer(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip(err)
	}
	s, root := serverService(t)
	if err := os.Mkdir(filepath.Join(root, "site"), 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	_ = ln.Close()

	command := "echo 'Ready at http://127.0.0.1:" + port + "/start' && " + python + " -m http.server --bind 127.0.0.1 " + port
	for _, bad := range [][4]string{{"/", "/", "", command}, {root, "/", "", command}, {root, root, "../x", command}, {root, root, "", " "}, {root, root, "", "a\nb"}} {
		if _, err := s.StartServer(bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Errorf("started %q", bad)
		}
	}
	id, err := s.StartServer(root, root, "site", command)
	if err != nil {
		t.Fatal(err)
	}
	want := "http://localhost:" + port + "/start"
	if at, err := s.answer(id); err != nil || at != want {
		past, _ := s.terminals().sessions.Past(id)
		t.Fatalf("answer = %q, %v\n%s", at, err, past)
	}
	if again, err := s.StartServer(root, root, "site", command); err != nil || again != id {
		t.Errorf("started it twice: %v, %v", again, err)
	}
	mine := func() (out []PageServer) {
		for _, v := range s.Servers() {
			if strings.Contains(v.Address, ":"+port) {
				out = append(out, v)
			}
		}
		return out
	}
	if got := mine(); len(got) != 1 || got[0] != (PageServer{Address: want, Name: filepath.Base(root), Folder: "site", Terminal: id, Started: true}) {
		t.Errorf("servers = %+v", got)
	}
	if !strings.Contains(s.runningNow(), want) {
		t.Errorf("agents hear %q", s.runningNow())
	}
	if err := s.StopServer("nope"); err == nil {
		t.Error("stopped somebody else's terminal")
	}
	if err := s.StopServer(id); err != nil {
		t.Error(err)
	}
	for range 40 {
		if len(mine()) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Error("the server still runs")
}

func TestServerThatFails(t *testing.T) {
	s, root := serverService(t)
	id, err := s.StartServer(root, root, "", "echo 'Error: it'\"'\"'s broken' && false")
	if err != nil {
		t.Fatal(err)
	}
	if at, err := s.answer(id); err == nil || err.Error() != "the command ended. Error: it's broken" {
		t.Errorf("answer = %q, %v", at, err)
	}
	if _, err := s.terminals().sessions.Past(id); err != nil {
		t.Error("the terminal is gone, so nobody can see what went wrong")
	}
	if id, err = s.StartServer(root, root, "", "sleep 100"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	_ = s.terminals().sessions.Write(id, []byte{3})
	if _, err := s.answer(id); err == nil {
		t.Error("Ctrl+C didn't stop the command")
	}
	if _, err := s.terminals().sessions.Past(id); err != nil {
		t.Error("Ctrl+C closed the terminal")
	}
}
