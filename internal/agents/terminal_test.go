package agents

import "testing"

func TestInTerminal(t *testing.T) {
	for args, want := range map[string]string{
		"claude --model x": "claude-code", "/usr/local/bin/codex": "codex", "node /opt/bin/gemini": "gemini",
		"node /opt/lib/opencode.js run": "opencode", "vim claude.md": "", "cat codex": "", "": "", "node": "",
	} {
		if a, _ := InTerminal(args); a.ID != want {
			t.Errorf("%q: %q, want %q", args, a.ID, want)
		}
	}
}
