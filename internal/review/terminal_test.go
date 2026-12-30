package review

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestStateFromHooks(t *testing.T) {
	for _, c := range []struct {
		raw  map[string]any
		want string
	}{
		{map[string]any{"hook_event_name": "SessionStart", "source": "startup"}, "ready"},
		{map[string]any{"hook_event_name": "SessionStart", "source": "compact"}, ""},
		{map[string]any{"hook_event_name": "UserPromptSubmit"}, "working"},
		{map[string]any{"hook_event_name": "PermissionRequest"}, "waiting"},
		{map[string]any{"hook_event_name": "Notification", "notification_type": "idle_prompt"}, ""},
		{map[string]any{"hook_event_name": "Notification", "notification_type": "permission_prompt"}, "waiting"},
		{map[string]any{"hook_event_name": "Stop"}, "ready"},
	} {
		if got := claudeCodeState(c.raw); got != c.want {
			t.Errorf("%v: %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestStatusHookSaysNothingToTheAgent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, program := range []string{"Other", "Dogumentor"} {
		t.Setenv("TERM_PROGRAM", program)
		var out bytes.Buffer
		_ = RunHook(dir, "claude-code", HookStatus, strings.NewReader(`{"hook_event_name":"Stop","session_id":"`+program+`","cwd":"/x"}`), &out, time.Now())
		if out.Len() > 0 {
			t.Fatalf("wrote %q", out.String())
		}
		if _, ok := GetSession(dir, program); ok != (program == "Dogumentor") {
			t.Fatalf("%s: session recorded: %v", program, ok)
		}
	}
	if err := RunHook(dir, "gemini", HookStatus, strings.NewReader("{}"), &bytes.Buffer{}, time.Now()); err == nil {
		t.Fatal("an agent without a status hook")
	}
}
