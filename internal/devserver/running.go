package devserver

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Listener is a program that waits for connections on a port.
type Listener struct {
	PID  int
	Port int
	// Dir is the folder the program runs in.
	Dir string
}

// Here tells whether a host is this computer.
func Here(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	ip := net.ParseIP(host)
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || (ip != nil && (ip.IsLoopback() || ip.IsUnspecified()))
}

func lsof(ctx context.Context, args ...string) string {
	path, err := exec.LookPath("lsof")
	if err != nil {
		path = "/usr/sbin/lsof"
	}
	// lsof fails when one of several things it looked for isn't there.
	b, _ := exec.CommandContext(ctx, path, args...).Output()
	return string(b)
}

// Listeners lists the user's programs that can be reached on localhost.
func Listeners(ctx context.Context) []Listener {
	out := parseListeners(lsof(ctx, "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pn"))
	if len(out) == 0 {
		return nil
	}
	var pids []string
	for _, l := range out {
		if p := strconv.Itoa(l.PID); !slices.Contains(pids, p) {
			pids = append(pids, p)
		}
	}
	dirs := parseDirs(lsof(ctx, "-a", "-d", "cwd", "-p", strings.Join(pids, ","), "-F", "pn"))
	for i := range out {
		out[i].Dir = dirs[out[i].PID]
	}
	return out
}

func parseListeners(text string) []Listener {
	var out []Listener
	pid := 0
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if n, ok := strings.CutPrefix(line, "p"); ok {
			pid, _ = strconv.Atoi(n)
		}
		at, ok := strings.CutPrefix(line, "n")
		if !ok {
			continue
		}
		host, port, err := net.SplitHostPort(at)
		if err != nil || (host != "*" && !Here(host)) {
			continue
		}
		if n, err := strconv.Atoi(port); err == nil && !slices.ContainsFunc(out, func(l Listener) bool { return l.PID == pid && l.Port == n }) {
			out = append(out, Listener{PID: pid, Port: n})
		}
	}
	return out
}

func parseDirs(text string) map[int]string {
	out := map[int]string{}
	pid := 0
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\n")
		if n, ok := strings.CutPrefix(line, "p"); ok {
			pid, _ = strconv.Atoi(n)
		} else if dir, ok := strings.CutPrefix(line, "n"); ok {
			out[pid] = dir
		}
	}
	return out
}

// Parents gives the parent of each process.
func Parents(ctx context.Context) map[int]int {
	b, _ := exec.CommandContext(ctx, "/bin/ps", "-axo", "pid=,ppid=").Output()
	out := map[int]int{}
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) == 2 {
			pid, _ := strconv.Atoi(f[0])
			out[pid], _ = strconv.Atoi(f[1])
		}
	}
	return out
}

// Under finds which of the processes in tops started pid, or 0.
func Under(parents map[int]int, pid int, tops []int) int {
	for range 64 {
		if slices.Contains(tops, pid) {
			return pid
		}
		up, ok := parents[pid]
		if !ok || up <= 1 {
			return 0
		}
		pid = up
	}
	return 0
}

// Answer is what a port gives a browser.
type Answer int

const (
	NoPage Answer = iota
	// Slow: it took the request, but nothing came back yet. Some dev servers
	// build the page first.
	Slow
	HTTP
	HTTPS
)

const (
	answerTime = 1500 * time.Millisecond
	askAgain   = 30 * time.Second
)

// Probe asks ports for a page, and remembers the answers.
type Probe struct {
	mu    sync.Mutex
	known map[Listener]answered
}

type answered struct {
	Answer
	at time.Time
}

var asker = &http.Client{
	Timeout:       answerTime,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		// Only whether it's a page counts here, not who signed it.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	},
}

// Ask finds out whether a port gives a page. An earlier "no" counts for a
// while, unless it has to be fresh.
func (p *Probe) Ask(ctx context.Context, l Listener, fresh bool) Answer {
	p.mu.Lock()
	k, ok := p.known[l]
	p.mu.Unlock()
	if ok && (k.Answer >= HTTP || !fresh && k.Answer == NoPage && time.Since(k.at) < askAgain) {
		return k.Answer
	}
	got := ask(ctx, "http", l.Port)
	if got == NoPage {
		got = ask(ctx, "https", l.Port)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.known == nil || len(p.known) > 500 {
		p.known = map[Listener]answered{}
	}
	p.known[l] = answered{got, time.Now()}
	return got
}

func ask(ctx context.Context, scheme string, port int) Answer {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://localhost:"+strconv.Itoa(port)+"/", nil)
	if err != nil {
		return NoPage
	}
	req.Header.Set("Accept", "text/html")
	res, err := asker.Do(req)
	if err != nil {
		if e, ok := err.(*url.Error); ok && e.Timeout() && scheme == "http" {
			return Slow
		}
		return NoPage
	}
	defer res.Body.Close()
	redirects := res.StatusCode >= 300 && res.StatusCode < 400 && res.Header.Get("Location") != ""
	if !redirects && !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		return NoPage
	}
	if scheme == "https" {
		return HTTPS
	}
	return HTTP
}

var (
	escapes = regexp.MustCompile("\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)|\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b[()][A-Z0-9]")
	link    = regexp.MustCompile("https?://[^\\s\"'<>()`\x1b]+")
)

// Plain takes the colors and other codes out of a terminal's output.
func Plain(output string) string {
	return strings.ReplaceAll(escapes.ReplaceAllString(output, ""), "\r", "")
}

// Printed finds the addresses on this computer that a server printed, by port.
// The first one counts: later ones may be from its log of requests.
func Printed(output string) map[int]string {
	out := map[int]string{}
	for _, text := range link.FindAllString(Plain(output), -1) {
		u, err := url.Parse(strings.TrimRight(text, ".,;:!*"))
		if err != nil || !Here(u.Hostname()) {
			continue
		}
		port, _ := strconv.Atoi(u.Port())
		if port == 0 || out[port] != "" {
			continue
		}
		if ip := net.ParseIP(u.Hostname()); ip != nil {
			u.Host = "localhost:" + u.Port()
		}
		if u.Path == "" {
			u.Path = "/"
		}
		out[port] = u.String()
	}
	return out
}
