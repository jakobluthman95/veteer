package connect

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/veteer/internal/term"
)

const ompMarker = "// @veteer-managed"

func ompExtensionPath(home string) string {
	return filepath.Join(home, ".omp", "agent", "extensions", "veteer.ts")
}

// removeOldOmp plans removing the extension from when Veteer was called
// Dogumentor, so events aren't handled twice.
func removeOldOmp(home string) (Step, bool) {
	path := filepath.Join(filepath.Dir(ompExtensionPath(home)), "dogumentor.ts")
	b, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(b, []byte("// @dogumentor-managed")) {
		return Step{}, false
	}
	return Step{Part: PartHooks, Kind: KindChange, Path: path, Note: "Remove Dogumentor's old extension " + term.Tildify(path),
		apply: func() (string, error) { return "Removed " + term.Tildify(path), os.Remove(path) }}, true
}

func ompExtension(exe string) []byte {
	q, _ := json.Marshal(exe)
	return []byte(strings.ReplaceAll(ompTemplate, "__VTR__", string(q)))
}

const ompTemplate = ompMarker + `
// Added by vtr connect omp. vtr disconnect omp removes it.
import { spawn } from "node:child_process"

const VTR = __VTR__

function vtr(event: string, payload: Record<string, unknown>): Promise<any> {
  return new Promise((resolve) => {
    let out = ""
    let child
    try {
      child = spawn(VTR, ["review", "hook", event, "--agent", "omp"], { stdio: ["pipe", "pipe", "ignore"] })
    } catch {
      resolve(null)
      return
    }
    child.stdout.on("data", (d: Buffer) => (out += d.toString()))
    child.on("error", () => resolve(null))
    child.on("close", () => {
      try {
        resolve(out.trim() ? JSON.parse(out) : null)
      } catch {
        resolve(null)
      }
    })
    child.stdin.end(JSON.stringify(payload))
  })
}

function sessionOf(ctx: any): string {
  try {
    return ctx?.sessionManager?.getSessionId?.() ?? ""
  } catch {
    return ""
  }
}

export default function (pi: any) {
  pi.on("session_start", async (_event: any, ctx: any) => {
    const r = await vtr("session", { session_id: sessionOf(ctx), cwd: ctx?.cwd ?? process.cwd() })
    if (r?.context) {
      pi.sendMessage({ customType: "veteer", content: r.context, display: true }, { deliverAs: "nextTurn" })
    }
  })

  pi.on("before_agent_start", async (_event: any, ctx: any) => {
    const r = await vtr("prompt", { session_id: sessionOf(ctx), cwd: ctx?.cwd ?? process.cwd() })
    if (r?.context) {
      return { message: { customType: "veteer", content: r.context, display: true } }
    }
  })

  pi.on("plan_review_requested", (event: any, ctx: any) => {
    vtr("plan", {
      session_id: event?.sessionId ?? sessionOf(ctx),
      cwd: ctx?.cwd ?? process.cwd(),
      plan: event?.planContent ?? "",
    }).then((r) => {
      if (r?.decision === "approve") ctx.resolvePlanReview(event.reviewId, "execute")
      else if (r?.decision === "changes") ctx.resolvePlanReview(event.reviewId, "refine", { feedback: r.feedback })
    })
  })
}
`
