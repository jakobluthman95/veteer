import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { AlertTriangle, Loader2, Package } from "lucide-react";
import { Button } from "@/components/ui/button";
import { CodeReviewService, errorMessage } from "@/lib/api";

export type InstallPlan = { app: string; dir: string; command: string; outdated?: boolean; running?: boolean };

export function InstallPackages({ root, path, plan, onInstalled }: { root: string; path: string; plan: InstallPlan; onInstalled: () => void }) {
  const [running, setRunning] = useState(false);
  const [line, setLine] = useState("");
  const [error, setError] = useState("");
  const live = useRef(true);
  const stopped = useRef(false);
  const done = useRef(onInstalled);
  done.current = onInstalled;

  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);

  useEffect(
    () =>
      Events.On("preview:install", (ev) => {
        const m = JSON.parse(String(ev.data)) as { dir: string; line: string };
        if (m.dir === plan.dir) setLine(m.line);
      }),
    [plan.dir],
  );

  const install = useCallback(async () => {
    stopped.current = false;
    setRunning(true);
    setError("");
    setLine("");
    try {
      await CodeReviewService.InstallPackages(root, path);
      if (live.current) done.current();
    } catch (err) {
      if (live.current && !stopped.current) setError(errorMessage(err));
    } finally {
      if (live.current) setRunning(false);
    }
  }, [root, path]);

  useEffect(() => {
    if (plan.running) install();
  }, [plan, install]);

  const stop = () => {
    stopped.current = true;
    CodeReviewService.StopInstall(plan.dir);
  };

  return (
    <div className="grid min-h-0 flex-1 place-items-center overflow-auto p-6">
      <div className="grid w-full max-w-xl min-w-0 gap-3 text-sm">
        <h3 className="flex items-center gap-2 text-base font-medium">
          <Package className="size-4 shrink-0" />
          {plan.outdated ? "The packages have changed" : "The packages aren't installed yet"}
        </h3>
        <p className="text-muted-foreground">
          {plan.outdated
            ? `The lock file changed since the packages for ${plan.app} were installed. Update them to see the preview as it should be.`
            : `The preview runs ${plan.app} for real, so it needs the project's packages. Install them once, and the preview opens when they're ready.`}
        </p>
        <dl className="bg-muted grid gap-2 rounded-md px-3 py-2 text-xs">
          <div>
            <dt className="text-muted-foreground">Runs</dt>
            <dd className="font-mono [overflow-wrap:anywhere]">{plan.command}</dd>
          </div>
          <div>
            <dt className="text-muted-foreground">In</dt>
            <dd className="font-mono [overflow-wrap:anywhere]">{plan.dir}</dd>
          </div>
        </dl>
        <p className="text-muted-foreground text-xs">This downloads packages and runs the project&apos;s own install scripts, so only do it for code you trust.</p>
        {error && (
          <div role="alert" className="border-destructive/40 bg-destructive/10 grid min-w-0 gap-1.5 rounded-md border px-3 py-2 text-xs">
            <span className="flex items-center gap-1.5 font-medium">
              <AlertTriangle className="size-3.5 shrink-0" /> The install didn&apos;t work
            </span>
            <pre className="max-h-52 overflow-auto font-mono whitespace-pre-wrap [overflow-wrap:anywhere]">{error}</pre>
          </div>
        )}
        <div className="flex min-w-0 items-center gap-2">
          {running ? (
            <Button size="sm" variant="outline" onClick={stop}>
              Stop
            </Button>
          ) : (
            <Button size="sm" onClick={install}>
              {error ? "Try again" : plan.outdated ? "Update packages" : "Install packages"}
            </Button>
          )}
          {error && !running && (
            <Button size="sm" variant="outline" onClick={onInstalled}>
              Preview anyway
            </Button>
          )}
          <span role="status" className="text-muted-foreground flex min-w-0 items-center gap-1.5 text-xs">
            {running && (
              <>
                <Loader2 className="size-3.5 shrink-0 animate-spin" /> Installing…
              </>
            )}
          </span>
          {running && line && <span className="text-muted-foreground min-w-0 truncate font-mono text-xs">{line}</span>}
        </div>
      </div>
    </div>
  );
}
