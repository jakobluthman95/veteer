package connect

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

// statusEvents are the hooks that tell what a session is doing.
var statusEvents = []string{"SessionStart", "UserPromptSubmit", "PermissionRequest", "Notification", "Stop", "StopFailure"}

// stepHooks are the hooks that tell which step an agent takes, with the tools
// each is for. They run on the side, so the agent never waits for them.
var stepHooks = map[string]string{
	"PreToolUse":  "Bash|Grep|Glob|WebFetch|WebSearch|Agent|Task",
	"PostToolUse": "Read|Edit|MultiEdit|Write|NotebookEdit",
}

// TerminalCommand is the command that starts an agent in Dogumentor's
// terminal. Where the agent can take hooks for one launch, they report its
// state; they are written to dir, and the agent's own settings stay as they
// are.
func TerminalCommand(a agents.Agent, exe, dir string) (string, error) {
	if a.Terminal == nil {
		return "", os.ErrNotExist
	}
	cmd := a.Terminal.Command
	if a.Terminal.Hooks == "" || exe == "" {
		return cmd, nil
	}
	name, content := "", []byte(nil)
	switch a.Terminal.Hooks {
	case agents.HookSettings:
		hook := map[string]any{"type": "command", "command": hookCommand(exe, a.ID, "status", true), "timeout": 10}
		events := map[string]any{}
		for _, e := range statusEvents {
			events[e] = []any{map[string]any{"hooks": []any{hook}}}
		}
		step := maps.Clone(hook)
		step["async"] = true
		for e, tools := range stepHooks {
			events[e] = []any{map[string]any{"matcher": tools, "hooks": []any{step}}}
		}
		b, err := marshal(map[string]any{"hooks": events})
		if err != nil {
			return "", err
		}
		name, content = a.ID+".json", b
	case agents.HookExtension:
		q, _ := json.Marshal(exe)
		name, content = a.ID+".ts", []byte(strings.ReplaceAll(ompStatus, "__DGM__", string(q)))
	default:
		return cmd, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		return "", err
	}
	return cmd + " " + a.Terminal.HookFlag + " '" + strings.ReplaceAll(path, "'", `'\''`) + "'", nil
}

const ompStatus = `// Written by Dogumentor each time it starts OMP in its terminal.
import { spawn } from "node:child_process"

const DGM = __DGM__

export default function (pi: any) {
  let last: Promise<void> = Promise.resolve()
  const tell = (state: string, ctx: any, step: any = {}) => {
    let session = ""
    try {
      session = ctx?.sessionManager?.getSessionId?.() ?? ""
    } catch {}
    const body = JSON.stringify({ session_id: session, cwd: ctx?.cwd ?? process.cwd(), state, ...step })
    last = last.then(
      () =>
        new Promise((done) => {
          try {
            const child = spawn(DGM, ["review", "hook", "status", "--agent", "omp"], { stdio: ["pipe", "ignore", "ignore"] })
            child.on("error", () => done())
            child.on("close", () => done())
            child.stdin.on("error", () => {})
            child.stdin.end(body)
          } catch {
            done()
          }
        }),
    )
  }
  const on = (event: string, state: string, when = (_e: any) => true) =>
    pi.on(event, (e: any, ctx: any) => {
      if (when(e)) tell(state, ctx)
    })
  const asks = (e: any) => e?.toolName === "ask"
  on("session_start", "ready")
  on("agent_start", "working")
  on("agent_end", "ready")
  on("tool_approval_requested", "waiting")
  on("tool_approval_resolved", "working")
  on("tool_execution_start", "waiting", asks)
  on("tool_execution_end", "working", asks)
  on("plan_review_requested", "waiting")

  const text = (v: any) => (typeof v === "string" ? v.slice(0, 500) : undefined)
  pi.on("tool_execution_start", (e: any, ctx: any) => {
    if (!["bash", "grep", "glob", "web_search", "task"].includes(e?.toolName)) return
    const a = e.args ?? {}
    tell("", ctx, { tool: e.toolName, args: { i: text(a.i), command: text(a.command), pattern: text(a.pattern), path: text(a.path), query: text(a.query) } })
  })
  pi.on("tool_execution_end", (e: any, ctx: any) => {
    if (e?.isError || !["read", "edit", "write"].includes(e?.toolName)) return
    const d = e.result?.details ?? {}
    const shown = d.displayContent
    const part = shown?.startLine > 1
    tell("", ctx, {
      tool: e.toolName,
      details: {
        path: d.path,
        resolvedPath: d.resolvedPath,
        firstChangedLine: d.firstChangedLine,
        source: d.meta?.source,
        startLine: part ? shown.startLine : undefined,
        lines: part && typeof shown.text === "string" ? shown.text.split("\n").length : undefined,
      },
    })
  })
}
`
