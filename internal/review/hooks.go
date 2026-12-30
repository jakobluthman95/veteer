package review

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

// Hook events Dogumentor handles, whatever the agent calls them.
const (
	HookPlan    = "plan"    // the agent finished a plan and waits for approval
	HookPrompt  = "prompt"  // the user sent a message
	HookSession = "session" // a session started
	HookStatus  = "status"  // what the agent does now, for Dogumentor's terminal
)

// hookEvent is what an adapter reads from an agent's hook input.
type hookEvent struct {
	SessionID string
	Cwd       string
	Plan      string
}

// planResult is the user's decision on a plan, for an adapter to answer with.
type planResult struct {
	Review   *Review
	Feedback string
}

type adapter struct {
	parse func(event string, raw map[string]any) hookEvent
	// context writes text for the agent to read this turn.
	context func(event string, text string, out io.Writer) error
	// plan answers a plan hook; nil result means leave the agent's own UI.
	plan  func(res *planResult, out io.Writer) error
	label func() string
	// state reads what the agent does now from a status hook.
	state func(raw map[string]any) string
	// doing reads the step the agent takes from a status hook, if it's one.
	doing func(raw map[string]any) *Doing
}

var adapters = map[string]adapter{
	"claude-code": {
		parse: func(_ string, raw map[string]any) hookEvent {
			return hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd"), Plan: str(raw, "tool_input", "plan")}
		},
		context: func(event string, text string, out io.Writer) error {
			name := "UserPromptSubmit"
			if event == HookSession {
				name = "SessionStart"
			}
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": name, "additionalContext": text}})
		},
		plan: func(res *planResult, out io.Writer) error {
			var decision map[string]any
			switch res.Review.Decision {
			case Approved:
				decision = map[string]any{"behavior": "allow"}
				if res.Review.Mode != "" {
					decision["updatedPermissions"] = []map[string]any{
						{"type": "setMode", "mode": res.Review.Mode, "destination": "session"},
					}
				}
			case Changes:
				decision = map[string]any{"behavior": "deny", "message": res.Feedback +
					"\nRevise the plan to address every comment, then call ExitPlanMode again so the user can review the new version."}
			default:
				return nil
			}
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": "PermissionRequest", "decision": decision}})
		},
		label: claudeCodeLabel,
		state: claudeCodeState,
		doing: claudeCodeDoing,
	},
	"codex": {
		parse: func(_ string, raw map[string]any) hookEvent {
			return hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd")}
		},
		context: func(event string, text string, out io.Writer) error {
			name := "UserPromptSubmit"
			if event == HookSession {
				name = "SessionStart"
			}
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{
				"hookEventName": name, "additionalContext": text}})
		},
	},
	"cursor": {
		parse: func(_ string, raw map[string]any) hookEvent {
			cwd := str(raw, "cwd")
			if roots, ok := raw["workspace_roots"].([]any); ok && cwd == "" && len(roots) > 0 {
				cwd, _ = roots[0].(string)
			}
			id := str(raw, "session_id")
			if id == "" {
				id = str(raw, "conversation_id")
			}
			return hookEvent{SessionID: id, Cwd: cwd}
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"additional_context": text})
		},
	},
	"gemini": {
		parse: func(_ string, raw map[string]any) hookEvent {
			ev := hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd")}
			if name := str(raw, "tool_input", "plan_filename"); name != "" {
				ev.Plan = readPlanFile(name, ev.Cwd, os.Getenv("GEMINI_PLANS_DIR"))
			}
			if ev.Plan == "" {
				ev.Plan = str(raw, "tool_input", "plan")
			}
			return ev
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"hookSpecificOutput": map[string]any{"additionalContext": text}})
		},
		plan: func(res *planResult, out io.Writer) error {
			switch res.Review.Decision {
			case Approved:
				return writeJSON(out, map[string]any{"decision": "allow"})
			case Changes:
				return writeJSON(out, map[string]any{"decision": "deny", "reason": res.Feedback +
					"\nRevise the plan to address every comment, then exit plan mode again so the user can review the new version."})
			}
			return nil
		},
	},
	"antigravity": {
		parse: func(_ string, raw map[string]any) hookEvent {
			cwd := str(raw, "cwd")
			if paths, ok := raw["workspacePaths"].([]any); ok && cwd == "" && len(paths) > 0 {
				cwd, _ = paths[0].(string)
			}
			return hookEvent{SessionID: str(raw, "conversationId"), Cwd: cwd}
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"injectSteps": []any{
				map[string]any{"systemMessage": map[string]any{"systemMessage": text}}}})
		},
	},
	"omp": {
		state: func(raw map[string]any) string { return str(raw, "state") },
		doing: ompDoing,
		parse: func(_ string, raw map[string]any) hookEvent {
			return hookEvent{SessionID: str(raw, "session_id"), Cwd: str(raw, "cwd"), Plan: str(raw, "plan")}
		},
		context: func(_ string, text string, out io.Writer) error {
			return writeJSON(out, map[string]any{"context": text})
		},
		plan: func(res *planResult, out io.Writer) error {
			switch res.Review.Decision {
			case Approved:
				return writeJSON(out, map[string]any{"decision": "approve"})
			case Changes:
				return writeJSON(out, map[string]any{"decision": "changes", "feedback": res.Feedback +
					"\nRevise the plan to address every comment, then submit it for review again."})
			}
			return nil
		},
	},
}

// HookAgents lists the agents dgm review hook has an adapter for.
func HookAgents() []string {
	var out []string
	for _, a := range agents.All() {
		if _, ok := adapters[a.ID]; ok {
			out = append(out, a.ID)
		}
	}
	return out
}

// HasHook reports whether the agent has an adapter for event.
func HasHook(agentID, event string) bool {
	ad, ok := adapters[agentID]
	if !ok {
		return false
	}
	if event == HookPlan {
		return ad.plan != nil
	}
	return ad.context != nil
}

// RunHook handles one hook call from an agent: it reads the agent's hook
// input from in and answers on out in that agent's format.
func RunHook(dir, agentID, event string, in io.Reader, out io.Writer, now time.Time) error {
	ad, ok := adapters[agentID]
	if !ok {
		return fmt.Errorf("no hooks for agent %q (one of: %s)", agentID, strings.Join(HookAgents(), ", "))
	}
	var raw map[string]any
	if err := json.NewDecoder(in).Decode(&raw); err != nil {
		return err
	}
	ev := ad.parse(event, raw)
	label := agents.Label(agentID)
	if ad.label != nil {
		label = ad.label()
	}
	if event == HookStatus {
		if ad.state == nil {
			return fmt.Errorf("%s has no status hook", label)
		}
		if !InTerminal() {
			return nil
		}
		if _, ok := GetSession(dir, ev.SessionID); !ok {
			seen(dir, agentID, label, ev, now)
		}
		r := TerminalReport{Agent: agentID, Session: ev.SessionID, State: ad.state(raw), At: now}
		if ad.doing != nil {
			r.Doing = ad.doing(raw)
		}
		return tellTerminal(dir, r)
	}
	switch event {
	case HookPlan:
		if ad.plan == nil {
			return fmt.Errorf("%s has no plan hook", label)
		}
		return planHook(dir, agentID, label, ev, ad, out)
	case HookPrompt, HookSession:
		if ev.SessionID == "" {
			return nil
		}
		seen(dir, agentID, label, ev, now)
		if InTerminal() {
			_ = tellTerminal(dir, TerminalReport{Agent: agentID, Session: ev.SessionID})
		}
		text := InboxText(TakeInbox(dir, []string{TargetSession + ev.SessionID}, now))
		if text == "" {
			return nil
		}
		return ad.context(event, text, out)
	}
	return fmt.Errorf("unknown hook %q (plan, prompt, session or status)", event)
}

// seen records a session and how to reach it.
func seen(dir, agentID, label string, ev hookEvent, now time.Time) {
	if ev.SessionID == "" {
		return
	}
	_ = UpdateSession(dir, ev.SessionID, func(s *Session) {
		s.LastSeen = now
		s.Agent = agentID
		s.Client = label
		if ev.Cwd != "" {
			s.Cwd = ev.Cwd
		}
	})
	if a, ok := agents.Find(agentID); ok && a.InboxEnv[0] != "" {
		_ = RecordInbox(ev.SessionID, os.Getenv(a.InboxEnv[0]), os.Getenv(a.InboxEnv[1]), now)
	}
}

func planHook(dir, agentID, label string, ev hookEvent, ad adapter, out io.Writer) error {
	if strings.TrimSpace(ev.Plan) == "" || PlansFor(dir, agentID, ev.SessionID) != PlansInApp {
		return nil
	}
	r := &Review{
		Kind:    Plan,
		Title:   PlanTitle(ev.Plan),
		Content: ev.Plan,
		Session: ev.SessionID,
		Client:  label,
		Cwd:     ev.Cwd,
		Round:   1,
	}
	if a, ok := agents.Find(agentID); ok {
		r.Modes = a.PermissionModes
	}
	LinkPlan(dir, r, time.Now())
	got, err := Request(dir, r)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dgm:", err, "- showing the plan in the agent instead.")
		return nil
	}
	return ad.plan(&planResult{Review: got, Feedback: Feedback(got)}, out)
}

// PlanHook handles Claude Code's PermissionRequest for ExitPlanMode.
func PlanHook(dir string, in io.Reader, out io.Writer) error {
	return RunHook(dir, "claude-code", HookPlan, in, out, time.Now())
}

// PromptHook handles Claude Code's UserPromptSubmit.
func PromptHook(dir string, in io.Reader, out io.Writer, now time.Time) error {
	return RunHook(dir, "claude-code", HookPrompt, in, out, now)
}

// claudeCodeState is what Claude Code does after one of its hook events.
func claudeCodeState(raw map[string]any) string {
	switch str(raw, "hook_event_name") {
	case "SessionStart":
		if str(raw, "source") != "compact" {
			return "ready"
		}
	case "UserPromptSubmit":
		return "working"
	case "PermissionRequest":
		return "waiting"
	case "Notification":
		if t := str(raw, "notification_type"); t == "permission_prompt" || t == "elicitation_dialog" {
			return "waiting"
		}
	case "Stop", "StopFailure":
		return "ready"
	}
	return ""
}

// claudeCodeDoing reads a step from the hooks around a tool. Files are told
// after the tool ran, so they show the way it left them; the rest before, as
// it can take a while. Steps of subagents are left out: several can run at
// once.
func claudeCodeDoing(raw map[string]any) *Doing {
	if str(raw, "agent_id") != "" {
		return nil
	}
	cwd := str(raw, "cwd")
	switch str(raw, "hook_event_name") {
	case "PostToolUse":
		switch str(raw, "tool_name") {
		case "Read":
			line, count := 0, 0
			if num(raw, "tool_input", "offset") > 0 || num(raw, "tool_input", "limit") > 0 {
				line, count = num(raw, "tool_response", "file", "startLine"), num(raw, "tool_response", "file", "numLines")
			}
			return doingFile(DoingRead, cwd, str(raw, "tool_input", "file_path"), line, count)
		case "Edit", "MultiEdit", "Write":
			res, _ := raw["tool_response"].(map[string]any)
			line, count := patched(res["structuredPatch"])
			return doingFile(DoingEdit, cwd, str(raw, "tool_input", "file_path"), line, count)
		case "NotebookEdit":
			return doingFile(DoingEdit, cwd, str(raw, "tool_input", "notebook_path"), 0, 0)
		}
	case "PreToolUse":
		in := func(key string) string { return str(raw, "tool_input", key) }
		switch str(raw, "tool_name") {
		case "Bash":
			return doingText(DoingRun, in("description"), in("command"))
		case "Grep", "Glob":
			return doingText(DoingSearch, in("pattern"))
		case "WebFetch", "WebSearch":
			return doingText(DoingWeb, in("query"), in("url"))
		case "Agent", "Task":
			return doingText(DoingAgent, in("description"))
		}
	}
	return nil
}

// ompDoing reads a step from what Dogumentor's extension for OMP sends: the
// tool, its args and, for files, the details of its result.
func ompDoing(raw map[string]any) *Doing {
	cwd := str(raw, "cwd")
	in := func(key string) string { return str(raw, "args", key) }
	switch str(raw, "tool") {
	case "read":
		if str(raw, "details", "source", "type") != "path" {
			return nil
		}
		return doingFile(DoingRead, cwd, str(raw, "details", "source", "value"), num(raw, "details", "startLine"), num(raw, "details", "lines"))
	case "edit":
		return doingFile(DoingEdit, cwd, str(raw, "details", "path"), num(raw, "details", "firstChangedLine"), 1)
	case "write":
		return doingFile(DoingEdit, cwd, str(raw, "details", "resolvedPath"), 0, 0)
	case "bash":
		return doingText(DoingRun, in("i"), in("command"))
	case "grep":
		return doingText(DoingSearch, in("pattern"))
	case "glob":
		return doingText(DoingSearch, in("path"))
	case "web_search":
		return doingText(DoingWeb, in("query"))
	case "task":
		return doingText(DoingAgent, in("i"))
	}
	return nil
}

// claudeCodeLabel names Claude Code and the app it runs in, from the
// CLAUDE_CODE_ENTRYPOINT it sets for commands and hooks.
func claudeCodeLabel() string {
	switch ep := os.Getenv("CLAUDE_CODE_ENTRYPOINT"); {
	case ep == "claude-vscode":
		return "Claude Code (VS Code)"
	case ep == "cli":
		return "Claude Code (terminal)"
	case strings.Contains(ep, "desktop"):
		return "Claude Code (desktop app)"
	case strings.Contains(ep, "jetbrains"):
		return "Claude Code (JetBrains)"
	default:
		return "Claude Code"
	}
}

// shellAgent is the agent running this dgm command, when it says so through
// its session variable, with its session ID.
func shellAgent() (agents.Agent, string) {
	for _, a := range agents.All() {
		if a.SessionEnv == "" {
			continue
		}
		if id := os.Getenv(a.SessionEnv); id != "" {
			return a, id
		}
	}
	return agents.Agent{}, ""
}

func shellClient() string {
	a, id := shellAgent()
	if id == "" {
		return ""
	}
	if ad, ok := adapters[a.ID]; ok && ad.label != nil {
		return ad.label()
	}
	return a.Label
}

func shellSession() string {
	_, id := shellAgent()
	return id
}

func readPlanFile(name, cwd, plansDir string) string {
	var tries []string
	if filepath.IsAbs(name) {
		tries = append(tries, name)
	} else {
		if plansDir != "" {
			tries = append(tries, filepath.Join(plansDir, name))
		}
		if cwd != "" {
			tries = append(tries, filepath.Join(cwd, name))
		}
	}
	for _, p := range tries {
		if b, err := os.ReadFile(p); err == nil {
			return string(b)
		}
	}
	return ""
}

func str(m map[string]any, path ...string) string {
	var cur any = m
	for _, k := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = obj[k]
	}
	s, _ := cur.(string)
	return s
}

func writeJSON(out io.Writer, v any) error { return json.NewEncoder(out).Encode(v) }
