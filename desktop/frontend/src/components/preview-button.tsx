import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { PreviewIcon } from "@/components/icons";
import { openPreviewEvent } from "@/components/code-a11y";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { PreviewDialog, type NativePreview, type PreviewTarget } from "@/components/preview-dialog";
import type { InstallPlan, PackageChange } from "@/components/preview-install";
import { CodeReviewService, errorMessage, type CodeSession, type FileChange, type Target } from "@/lib/api";
import { stopJobs } from "@/lib/a11y-jobs";
import { decide, envOf, loadEnv, noEnv, saveEnv, type EnvOptions, type SavedEnv } from "@/lib/preview-env";
import { holdHosts, hostsSettled } from "@/lib/preview-hosts";

type Info = {
  offered: boolean;
  status: string;
  skipped?: string;
};

type Rendered = { targets: PreviewTarget[]; styleNote: string; noStyles: boolean; routes: string[]; setupFile: string; install?: InstallPlan; oldInstall?: InstallPlan; oldProblem: string; changed: PackageChange[]; native?: NativePreview; envNames: string[]; problem: string };

export function PreviewButton({
  file,
  session,
  onAddComment,
}: {
  file: FileChange;
  session: CodeSession;
  targets: Target[];
  onAddComment?: (line: number, body: string) => void;
}) {
  const [info, setInfo] = useState<Info | null>(null);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const [rendered, setRendered] = useState<Rendered | null>(null);

  useEffect(() => {
    let live = true;
    CodeReviewService.PreviewInfo(session.root, file).then((i) => live && setInfo(i as Info));
    return () => {
      live = false;
    };
  }, [session.root, file]);

  useEffect(() => {
    if (!open) return;
    const release = holdHosts(session.root);
    return () => {
      stopJobs(session.root, file.path);
      release();
    };
  }, [open, session.root, file.path]);

  const samePackages = useRef(false);
  const envApp = useRef("");
  const [saved, setSaved] = useState<SavedEnv>(noEnv);
  const [secrets, setSecrets] = useState<Record<string, string>>({});
  const env = useRef<Record<string, string>>({});
  useEffect(() => {
    if (open) return;
    setSecrets({});
    env.current = {};
  }, [open]);
  const render = useCallback(async () => {
    setOpen(true);
    setLoading(true);
    try {
      await hostsSettled(session.root);
      if (!envApp.current) {
        envApp.current = await CodeReviewService.PreviewApp(session.root, file.path);
      }
      if (!Object.keys(env.current).length) {
        const known = loadEnv(envApp.current);
        setSaved(known);
        env.current = envOf(known, {});
      }
      const r = await CodeReviewService.RenderPreview(session.root, session.mergeBase, file, samePackages.current, env.current);
      setRendered({
        targets: (r?.targets ?? []) as PreviewTarget[],
        styleNote: r?.styleNote ?? "",
        noStyles: !!r?.noStyles,
        routes: r?.routes ?? [],
        setupFile: r?.setupFile ?? "",
        install: r?.install ?? undefined,
        oldInstall: r?.oldInstall ?? undefined,
        oldProblem: r?.oldProblem ?? "",
        changed: r?.changed ?? [],
        envNames: r?.envNames ?? [],
        problem: r?.problem ?? "",
        native: (r?.native ?? undefined) as NativePreview | undefined,
      });
    } catch (err) {
      toast.error(errorMessage(err));
      setOpen(false);
    } finally {
      setLoading(false);
    }
  }, [session.root, session.mergeBase, file]);

  const applyEnv = (typed: Record<string, string>, shown: string[], samples: boolean, options: EnvOptions) => {
    const next = decide(saved, typed, shown, samples, options);
    const kept = { ...Object.fromEntries(Object.entries(secrets).filter(([n]) => !shown.includes(n))), ...next.secrets };
    setSaved(next.saved);
    setSecrets(kept);
    saveEnv(envApp.current, next.saved);
    env.current = envOf(next.saved, kept);
    render();
  };

  const openRef = useRef<() => void>(() => {});
  openRef.current = () => {
    if (info?.status === "ready") render();
  };
  useEffect(() => {
    const on = (e: Event) => {
      if ((e as CustomEvent<string>).detail === file.path) openRef.current();
    };
    window.addEventListener(openPreviewEvent, on);
    return () => window.removeEventListener(openPreviewEvent, on);
  }, [file.path]);

  if (!info?.offered || info.status === "none") return null;

  if (info.status === "skipped") {
    return (
      <Tooltip>
        <TooltipTrigger asChild>
          <span className="text-muted-foreground shrink-0 text-xs">No preview</span>
        </TooltipTrigger>
        <TooltipContent>{info.skipped}</TooltipContent>
      </Tooltip>
    );
  }

  return (
    <span className="flex shrink-0 items-center gap-1">
      <Tooltip>
        <TooltipTrigger asChild>
          <Button variant="outline" size="sm" className="h-6 text-xs" onClick={render}>
            <PreviewIcon />
            Generate preview
          </Button>
        </TooltipTrigger>
        <TooltipContent>The component old and new, drawn from the project's code</TooltipContent>
      </Tooltip>
      <PreviewDialog
        open={open}
        onOpenChange={setOpen}
        root={session.root}
        path={file.path}
        mergeBase={session.mergeBase}
        file={file}
        targets={rendered?.targets ?? []}
        styleNote={rendered?.styleNote ?? ""}
        noStyles={!!rendered?.noStyles}
        routes={rendered?.routes ?? []}
        setupFile={rendered?.setupFile ?? ""}
        native={rendered?.native}
        envNames={rendered?.envNames ?? []}
        problem={rendered?.problem ?? ""}
        savedEnv={saved}
        secrets={secrets}
        onEnv={applyEnv}
        install={rendered?.install}
        oldInstall={rendered?.oldInstall}
        oldProblem={rendered?.oldProblem ?? ""}
        changed={rendered?.changed ?? []}
        onSamePackages={() => {
          samePackages.current = true;
          render();
        }}
        onInstalled={render}
        loading={loading}
        onAddComment={onAddComment}
      />
    </span>
  );
}
