package terminal

import (
	"bufio"
	"os"
	"slices"
	"strings"
)

// Env is what a shell starts with: base, the environment the app itself was
// started with, without marks other terminals left there.
func Env(base []string, version string) []string {
	out := make([]string, 0, len(base)+5)
	hasLocale := false
	for _, kv := range base {
		name, value, _ := strings.Cut(kv, "=")
		switch {
		case name == "TERM", name == "COLORTERM", name == "TERM_SESSION_ID", name == "__CFBundleIdentifier",
			strings.HasPrefix(name, "TERM_PROGRAM"), strings.HasPrefix(name, "ITERM_"), strings.HasPrefix(name, "LC_TERMINAL"):
			continue
		case (name == "LANG" || name == "LC_ALL" || name == "LC_CTYPE") && value != "":
			hasLocale = true
		}
		out = append(out, kv)
	}
	if !hasLocale {
		out = append(out, "LANG=en_US.UTF-8")
	}
	return append(out, "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=Dogumentor", "TERM_PROGRAM_VERSION="+version)
}

// DefaultShell is the user's login shell.
func DefaultShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/zsh"
}

// Shells are the shells installed on this computer, the default one first.
func Shells() []string {
	out := []string{DefaultShell()}
	f, err := os.Open("/etc/shells")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(p, "/") || slices.Contains(out, p) {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}
