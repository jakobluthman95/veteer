package connect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

func TestTerminalCommand(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "it's here")
	find := func(id string) agents.Agent { a, _ := agents.Find(id); return a }

	got, err := TerminalCommand(find("claude-code"), "/bin/dgm", dir)
	if err != nil || !strings.HasPrefix(got, "claude --settings '") || !strings.Contains(got, `it'\''s here`) {
		t.Fatal(got, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "claude-code.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Hooks map[string][]hookEntry `json:"hooks"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	for _, e := range statusEvents {
		if h := file.Hooks[e]; len(h) != 1 || h[0].Hooks[0].Command != "/bin/dgm review hook status --agent claude-code 2>/dev/null || true" {
			t.Fatalf("%s: %+v", e, h)
		}
	}

	var steps struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Async bool `json:"async"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &steps); err != nil {
		t.Fatal(err)
	}
	for e, tools := range stepHooks {
		if h := steps.Hooks[e]; len(h) != 1 || h[0].Matcher != tools || !h[0].Hooks[0].Async {
			t.Fatalf("%s: %+v", e, h)
		}
	}
	if steps.Hooks["Stop"][0].Hooks[0].Async {
		t.Fatal("the state must arrive in order")
	}

	if got, _ := TerminalCommand(find("omp"), "/bin/dgm", dir); !strings.HasPrefix(got, "omp -e '") {
		t.Fatal(got)
	}
	if got, _ := TerminalCommand(find("codex"), "/bin/dgm", dir); got != "codex" {
		t.Fatal(got)
	}
	if got, _ := TerminalCommand(find("claude-code"), "", dir); got != "claude" {
		t.Fatal("without the dgm command it starts plain:", got)
	}
	if _, err := TerminalCommand(find("zed"), "/bin/dgm", dir); err == nil {
		t.Fatal("not a terminal agent")
	}
}
