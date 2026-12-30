package devserver

import (
	"context"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCommands(t *testing.T) {
	root := t.TempDir()
	nvm := t.TempDir()
	t.Setenv("NVM_DIR", nvm)
	write(t, filepath.Join(nvm, "nvm.sh"), "")
	write(t, filepath.Join(root, "package.json"), `{"packageManager":"pnpm@10.1.0","scripts":{"start":"x","dev:shop":"x","dev":"x","dev:ci":"x","build":"x","test":"x","startle":"x"}}`)
	write(t, filepath.Join(root, "apps/shop/package.json"), `{"scripts":{"dev":"x","dev it's":"x"}}`)
	write(t, filepath.Join(root, "apps/shop/.nvmrc"), "24")
	write(t, filepath.Join(root, "apps/old/package.json"), `{"scripts":{"serve":"x"}}`)
	write(t, filepath.Join(root, "apps/old/yarn.lock"), "")
	write(t, filepath.Join(root, "apps/broken/package.json"), `{`)
	write(t, filepath.Join(root, "node_modules/a/package.json"), `{"scripts":{"dev":"x"}}`)
	var got []string
	for _, c := range Commands(root) {
		got = append(got, c.Folder+"|"+c.Run)
	}
	want := []string{"|pnpm run dev", "|pnpm run dev:shop", "|pnpm run start", "apps/old|yarn run serve", "apps/shop|nvm use && pnpm run dev"}
	if !slices.Equal(got, want) {
		t.Errorf("commands = %q\nwant %q", got, want)
	}
	if got := Commands(t.TempDir()); got == nil || len(got) != 0 {
		t.Errorf("an empty folder gives %v", got)
	}
}

func TestParse(t *testing.T) {
	got := parseListeners("p12\nf3\nn127.0.0.1:3000\nf4\nn[::1]:3000\nf5\nn192.168.1.4:9000\np13\nf1\nn*:8080\nn[::]:8081\n")
	want := []Listener{{PID: 12, Port: 3000}, {PID: 13, Port: 8080}, {PID: 13, Port: 8081}}
	if !slices.Equal(got, want) {
		t.Errorf("listeners = %v", got)
	}
	if got := parseDirs("p12\nfcwd\nn/a b/c\np13\nfcwd\nn/\n"); !maps.Equal(got, map[int]string{12: "/a b/c", 13: "/"}) {
		t.Errorf("dirs = %v", got)
	}
}

func TestPrinted(t *testing.T) {
	got := Printed("  \x1b[32m➜\x1b[39m  Local:   \x1b[36mhttp://localhost:\x1b[1m5273\x1b[22m/shop/\x1b[39m\r\n" +
		"  Network: http://192.168.1.4:5273/\r\nListening on http://0.0.0.0:8000.\nGET http://localhost:8000/cart\n\x1b]8;;http://127.0.0.1:1/\x07here\x1b]8;;\x07 https://example.com:44/ http://localhost/")
	want := map[int]string{5273: "http://localhost:5273/shop/", 8000: "http://localhost:8000/"}
	if !maps.Equal(got, want) {
		t.Errorf("printed = %v", got)
	}
}

func TestUnder(t *testing.T) {
	parents := map[int]int{40: 30, 30: 20, 20: 1, 50: 51, 51: 50}
	if Under(parents, 40, []int{20}) != 20 || Under(parents, 20, []int{20}) != 20 || Under(parents, 40, []int{7}) != 0 || Under(parents, 50, []int{7}) != 0 {
		t.Error("wrong parent")
	}
}

func TestProbe(t *testing.T) {
	kind := "text/html; charset=utf-8"
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if kind == "slow" {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", kind)
		fmt.Fprint(w, "hi")
	})
	srv, tls := httptest.NewServer(page), httptest.NewTLSServer(page)
	defer srv.Close()
	defer tls.Close()
	at := func(s *httptest.Server) Listener {
		return Listener{PID: os.Getpid(), Port: s.Listener.Addr().(*net.TCPAddr).Port}
	}
	ctx := context.Background()
	var p Probe
	kind = "application/json"
	if got := p.Ask(ctx, at(srv), false); got != NoPage {
		t.Errorf("JSON = %v", got)
	}
	kind = "text/html"
	if got := p.Ask(ctx, at(srv), false); got != NoPage {
		t.Error("asked again right away")
	}
	if got := p.Ask(ctx, at(srv), true); got != HTTP {
		t.Errorf("a page = %v", got)
	}
	if got := p.Ask(ctx, at(tls), false); got != HTTPS {
		t.Errorf("an https page = %v", got)
	}
	kind = "slow"
	if got := new(Probe).Ask(ctx, at(srv), false); got != Slow {
		t.Errorf("a slow page = %v", got)
	}
	short, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	wd, _ := os.Getwd()
	if !slices.ContainsFunc(Listeners(short), func(l Listener) bool { return l.PID == os.Getpid() && l.Port == at(srv).Port && l.Dir == wd }) {
		t.Error("this program isn't among the listeners")
	}
}

func TestHere(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST.": true, "app.localhost": true, "127.0.0.1": true, "127.8.8.8": true, "::1": true, "0.0.0.0": true,
		"example.com": false, "localhost.example.com": false, "notlocalhost": false, "192.168.1.2": false, "127.0.0.1.nip.io": false, "": false,
	} {
		if Here(host) != want {
			t.Errorf("Here(%q) = %v", host, !want)
		}
	}
}
