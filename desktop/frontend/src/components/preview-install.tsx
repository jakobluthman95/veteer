import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { LoadingIcon, PackageIcon, WarningIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { CodeReviewService, errorMessage, type FileChange } from "@/lib/api";

export type InstallPlan = { app: string; dir: string; command: string; outdated?: boolean; running?: boolean; kit?: boolean; old?: boolean; packages?: number };
export type PackageChange = { name: string; from: string; to: string };

export function PackageChanges({ changes }: { changes: PackageChange[] }) {
  return (
    <ul className="grid gap-0.5 text-xs">
      {changes.slice(0, 8).map((c) => (
        <li key={c.name} className="[overflow-wrap:anywhere]">
          <code>{c.name}</code> <span className="text-muted-foreground">{!c.to ? `${c.from}, removed` : c.from === c.to ? `${c.from}, patched differently` : `${c.from} → ${c.to}`}</span>
        </li>
      ))}
      {changes.length > 8 && <li className="text-muted-foreground">and {changes.length - 8} more</li>}
    </ul>
  );
}

export function InstallPackages({
  root,
  mergeBase,
  file,
  plan,
  changes = [],
  onInstalled,
  onSamePackages,
}: {
  root: string;
  mergeBase: string;
  file: FileChange;
  plan: InstallPlan;
  changes?: PackageChange[];
  onInstalled: () => void;
  onSamePackages?: () => void;
}) {
  const old = !!plan.old;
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
      await CodeReviewService.InstallPackages(root, mergeBase, file, old);
      if (live.current) done.current();
    } catch (err) {
      if (live.current && !stopped.current) setError(errorMessage(err));
    } finally {
      if (live.current) setRunning(false);
    }
  }, [root, mergeBase, file, old]);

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
          <PackageIcon className="size-4 shrink-0" />
          {old ? "The old version uses other packages" : plan.kit ? (plan.outdated ? "The preview needs other packages now" : "Set up React Native previews") : plan.outdated ? "The packages have changed" : "The packages aren't installed yet"}
        </h3>
        <p className="text-muted-foreground">
          {old
            ? "This change updates or removes packages the component uses. To show the old version as it was, Dogumentor gets the code and packages from before the change. They go in its own folder; your project isn't changed."
            : plan.kit
            ? `Dogumentor draws ${plan.app}'s components in a browser with its own tools. It needs to download them, and the packages the app uses at the versions in its lock file: ${plan.packages} packages plus what they depend on. They go in Dogumentor's own folder and are used again for other branches and pull requests. The project isn't changed.`
            : plan.outdated
            ? `The lock file changed since the packages for ${plan.app} were installed. Update them to see the preview as it should be.`
            : `The preview runs ${plan.app} for real, so it needs the project's packages. Install them once, and the preview opens when they're ready.`}
        </p>
        {old && changes.length > 0 && <PackageChanges changes={changes} />}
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
        <p className="text-muted-foreground text-xs">
          {plan.kit
            ? "Install scripts don't run. Private packages use your own npm login; the ones that can't be downloaded are replaced in the preview."
            : "This downloads packages and runs the project's own install scripts, so only do it for code you trust."}
        </p>
        {error && (
          <div data-slot="notice" role="alert" className="border-destructive/40 bg-destructive/10 grid min-w-0 gap-1.5 rounded-md border px-3 py-2 text-xs">
            <span className="flex items-center gap-1.5 font-medium">
              <WarningIcon className="size-3.5 shrink-0" /> The install didn&apos;t work
            </span>
            <pre className="max-h-52 overflow-auto font-mono whitespace-pre-wrap [overflow-wrap:anywhere]">{error}</pre>
          </div>
        )}
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          {running ? (
            <Button size="sm" variant="outline" onClick={stop}>
              Stop
            </Button>
          ) : (
            <Button size="sm" onClick={install}>
              {error ? "Try again" : plan.kit || old ? "Download" : plan.outdated ? "Update packages" : "Install packages"}
            </Button>
          )}
          {old && !running && onSamePackages && (
            <Button size="sm" variant="outline" onClick={onSamePackages}>
              Use the new packages
            </Button>
          )}
          {error && !running && !old && (
            <Button size="sm" variant="outline" onClick={onInstalled}>
              Preview anyway
            </Button>
          )}
          <span role="status" className="text-muted-foreground flex min-w-0 items-center gap-1.5 text-xs">
            {running && (
              <>
                <LoadingIcon className="size-3.5 shrink-0 animate-spin" /> {plan.kit || old ? "Downloading…" : "Installing…"}
              </>
            )}
          </span>
          {running && line && <span className="text-muted-foreground min-w-0 truncate font-mono text-xs">{line}</span>}
        </div>
      </div>
    </div>
  );
}
