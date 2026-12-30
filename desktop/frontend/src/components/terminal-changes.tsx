import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { WorkerPoolContextProvider } from "@pierre/diffs/react";
import { toast } from "sonner";
import { CodeDiff } from "@/components/code-diff";
import { PlainCode, useScrollToSpot, type Spot } from "@/components/code-spot";
import { ChevronRightIcon, CodeReviewIcon, CrossIcon, FollowIcon, LoadingIcon, OpenInEditorIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { CodeReviewService, errorMessage, TerminalService, type ChangedFile, type FileVersions, type FollowedFile, type TerminalChanges } from "@/lib/api";
import { diffHighlighter, diffPool } from "@/lib/diff-worker";
import { relativeTime } from "@/lib/format";
import { newestEdit, stepWords } from "@/lib/terminal-follow";
import { changedFile, changesOpen, followOn, followPausedIn } from "@/lib/terminal-panels";
import { commentMessage } from "@/lib/terminal-text";
import type { TerminalTab } from "@/lib/terminals";
import { cn } from "@/lib/utils";

const recent = 6000;

/** Files longer than this are slow to draw in full. */
const longest = 5000;

/** Where the agent is: in a changed file, or in one that has no changes and is shown as it is. */
type At = { path: string; spot?: Spot; plain?: FollowedFile };

/** The files that change in a terminal's project while its agent works. */
export function TerminalChangesPanel({ tab, onOpenCode }: { tab: TerminalTab; onOpenCode: (root: string) => void }) {
  const [branch, setBranch] = useState(false);
  const [data, setData] = useState<TerminalChanges | null>(null);
  const [error, setError] = useState("");
  const working = useRef(false);
  working.current = tab.state === "working";
  const asked = useRef(0);
  const shownAsk = useRef(0);

  const refresh = useCallback(async () => {
    const ask = ++asked.current;
    const newest = () => ask > shownAsk.current && (shownAsk.current = ask);
    try {
      const next = await TerminalService.Changes(tab.dir, branch);
      if (newest()) {
        setData((old) => (old && JSON.stringify(old) === JSON.stringify(next) ? old : next));
        setError("");
      }
      return next;
    } catch (err) {
      if (newest()) {
        setData(null);
        setError(errorMessage(err));
      }
      return null;
    }
  }, [tab.dir, branch]);

  useEffect(() => {
    let live = true;
    let loading = false;
    let timer: ReturnType<typeof setTimeout>;
    setData(null);
    setError("");
    const load = async () => {
      if (!document.hidden) {
        loading = true;
        await refresh();
        loading = false;
      }
      if (live) timer = setTimeout(() => void load(), working.current ? 2000 : 5000);
    };
    const shown = () => {
      if (document.hidden || loading) return;
      clearTimeout(timer);
      void load();
    };
    void load();
    document.addEventListener("visibilitychange", shown);
    return () => {
      live = false;
      shownAsk.current = asked.current;
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", shown);
    };
  }, [refresh]);

  const follow = followOn.use() && !!tab.agent;
  const paused = followPausedIn.use() === tab.key;
  const following = follow && !paused;
  const [at, setAt] = useState<At | null>(null);
  const place = tab.place;
  const seen = useRef(0);
  const turn = useRef(tab);
  turn.current = tab;

  useEffect(() => {
    if (!follow) setAt(null);
  }, [follow]);

  useEffect(() => {
    if (!following) return;
    const { state, since, place } = turn.current;
    const began = state === "working" ? Date.parse(since) || Date.now() : Date.now();
    seen.current = place ? Date.parse(place.at) : began;
  }, [following]);

  useEffect(() => {
    if (!following || !place) return;
    let live = true;
    const spot = place.line ? { start: place.line, end: place.endLine, key: place.at } : undefined;
    void Promise.all([TerminalService.Followed(tab.dir, place.file), refresh()])
      .then(([file, now]) => {
        if (!live || !file.file) return;
        // A command or a subagent changed a file after this: that one is opened below.
        if (!turn.current.doing?.file && newestEdit(now?.files ?? [], Date.parse(place.at), turn.current)) return;
        const changed = now?.files?.some((f) => f.path === file.file);
        setAt({ path: file.file, spot, plain: changed ? undefined : file });
        changedFile.set(changed ? file.file : null);
      })
      .catch(() => null);
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [following, place?.at, tab.dir, refresh]);

  useEffect(() => {
    if (!following || !data) return;
    const file = newestEdit(data.files ?? [], seen.current, turn.current);
    if (!file) return;
    seen.current = Date.parse(String(file.modified));
    if (turn.current.doing?.file) return;
    let live = true;
    void TerminalService.Followed(tab.dir, `${data.root}/${file.path}`)
      .then((found) => {
        if (!live || !found.file || turn.current.doing?.file) return;
        setAt({ path: file.path });
        changedFile.set(file.path);
      })
      .catch(() => null);
    return () => {
      live = false;
    };
  }, [following, data, tab.dir]);

  const pause = () => following && followPausedIn.set(tab.key);

  const files = data?.files ?? [];
  const added = files.reduce((n, f) => n + f.additions, 0);
  const removed = files.reduce((n, f) => n + f.deletions, 0);

  return (
    <aside aria-label="Changes" className="bg-background flex h-full min-w-0 flex-1 flex-col overflow-hidden rounded-lg border">
      <div className="flex h-9 shrink-0 items-center gap-2 border-b pr-1 pl-3">
        <span className="text-sm font-medium">Changes</span>
        {files.length > 0 && (
          <span className="font-mono text-xs">
            <span className="text-success">+{added}</span> <span className="text-danger">−{removed}</span>
          </span>
        )}
        <div className="ml-auto flex items-center gap-0.5">
          {tab.agent && (
            <Button
              variant={follow ? "secondary" : "ghost"}
              size="sm"
              aria-pressed={follow}
              title={follow ? "Stop following the agent" : "Show the files the agent reads and edits, as it goes"}
              onClick={() => {
                followPausedIn.set(null);
                followOn.set(!follow);
              }}
            >
              <FollowIcon />
              Follow
            </Button>
          )}
          {data && (
            <Button variant="ghost" size="icon-sm" onClick={() => onOpenCode(data.root)} aria-label="Open in Code review" title="Open in Code review">
              <CodeReviewIcon />
            </Button>
          )}
          <Button variant="ghost" size="icon-sm" onClick={() => changesOpen.set(false)} aria-label="Close changes" title="Close changes">
            <CrossIcon />
          </Button>
        </div>
      </div>
      {follow && <FollowLine tab={tab} paused={paused} />}
      {!data?.folder && !error && (
        <div className="border-b p-2">
          <ToggleGroup
            type="single"
            size="sm"
            value={branch ? "branch" : "commit"}
            onValueChange={(v) => v && setBranch(v === "branch")}
            aria-label="Compare with"
          >
            <ToggleGroupItem value="commit" className="text-xs">
              Not committed
            </ToggleGroupItem>
            <ToggleGroupItem value="branch" className="text-xs">
              Whole branch
            </ToggleGroupItem>
          </ToggleGroup>
        </div>
      )}
      <div
        data-code-scroll
        className="min-h-0 flex-1 overflow-y-auto"
        onWheel={pause}
        onPointerDown={pause}
        onKeyDown={(e) => !["Tab", "Shift", "Meta", "Control", "Alt"].includes(e.key) && pause()}
      >
        {error ? (
          <p className="text-muted-foreground p-4 text-sm">{error}</p>
        ) : !data ? (
          <LoadingIcon className="text-muted-foreground m-4 animate-spin" />
        ) : (
          <WorkerPoolContextProvider poolOptions={diffPool} highlighterOptions={diffHighlighter}>
            {at?.plain && <PlainFileRow at={at} file={at.plain} root={data.root} following={following} />}
            {files.length === 0 && (
              <p className="text-muted-foreground p-4 text-sm">No changes since {data.base}. They show up here as they&apos;re made.</p>
            )}
            {files.map((f) => (
              <ChangedFileRow key={f.path} file={f} changes={data} tab={tab} spot={at?.path === f.path ? at.spot : undefined} following={following} />
            ))}
          </WorkerPoolContextProvider>
        )}
      </div>
    </aside>
  );
}

/** What the agent does now, and the way back to it after looking around. */
function FollowLine({ tab, paused }: { tab: TerminalTab; paused: boolean }) {
  const words = tab.doing && stepWords(tab.doing);
  const idle = tab.state === "working" ? "Working" : tab.state === "waiting" ? "Waiting for you" : "Shows what the agent does next";
  return (
    <div className="flex h-9 shrink-0 items-center gap-2 border-b pr-1 pl-3 text-xs">
      <p className="text-muted-foreground min-w-0 flex-1 truncate" title={tab.doing?.file || tab.doing?.text}>
        {words ? (
          <>
            {words.verb} <span className="text-foreground font-medium">{words.what}</span>
            {words.lines && `, ${words.lines}`}
          </>
        ) : (
          idle
        )}
      </p>
      {paused && (
        <>
          <span className="text-muted-foreground shrink-0">Paused</span>
          <Button variant="outline" size="xs" onClick={() => followPausedIn.set(null)}>
            Resume
          </Button>
        </>
      )}
    </div>
  );
}

function OpenInEditor({ root, path, line = 0 }: { root: string; path: string; line?: number }) {
  return (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={`Open ${path} in your editor`}
      title="Open in your editor"
      onClick={() => TerminalService.OpenFile(`${root}/${path}`, line).catch((err) => toast.error(errorMessage(err)))}
    >
      <OpenInEditorIcon />
    </Button>
  );
}

/** A file the agent is at that has no changes. */
function PlainFileRow({ at, file, root, following }: { at: At; file: FollowedFile; root: string; following: boolean }) {
  const row = useRef<HTMLElement>(null);
  const slash = file.file.lastIndexOf("/");
  const long = useMemo(() => file.text.split("\n").length > longest, [file.text]);
  useScrollToSpot(row, following ? at.spot?.key : undefined);
  useEffect(() => {
    row.current?.scrollIntoView({ block: "nearest" });
  }, [file.file]);
  return (
    <section ref={row} aria-label={file.file} className="border-b">
      <div className="bg-background sticky top-0 z-20 flex items-center gap-2 py-2 pr-1 pl-3 text-xs" title={file.file}>
        <span className="grid min-w-0">
          <span className="truncate font-mono">{file.file.slice(slash + 1)}</span>
          {slash > 0 && <span className="text-muted-foreground truncate font-mono">{file.file.slice(0, slash)}</span>}
        </span>
        <span className="text-muted-foreground ml-auto shrink-0">No changes</span>
        <OpenInEditor root={root} path={file.file} line={at.spot?.start} />
      </div>
      {file.error || long ? (
        <p className="text-muted-foreground px-3 pb-3 text-xs">{file.error || "This file is too long to show here. Open it in your editor instead."}</p>
      ) : (
        <PlainCode path={file.file} text={file.text} spot={at.spot} />
      )}
    </section>
  );
}

type RowProps = { file: ChangedFile; changes: TerminalChanges; tab: TerminalTab; spot?: Spot; following: boolean };

function ChangedFileRow({ file, changes, tab, spot, following }: RowProps) {
  const open = changedFile.use() === file.path;
  const [versions, setVersions] = useState<FileVersions | null>(null);
  const [now, setNow] = useState(false);
  const [drafting, setDrafting] = useState(false);
  const row = useRef<HTMLElement>(null);
  const modified = String(file.modified ?? "");
  const slash = file.path.lastIndexOf("/");

  useEffect(() => {
    const left = recent - (Date.now() - new Date(modified).getTime());
    setNow(left > 0);
    if (!(left > 0)) return;
    const t = setTimeout(() => setNow(false), left);
    return () => clearTimeout(t);
  }, [modified]);

  useEffect(() => {
    if (!open) {
      setDrafting(false);
      setVersions(null);
      return;
    }
    if (drafting) return;
    let live = true;
    CodeReviewService.Versions(changes.root, changes.mergeBase, file).then((v) => live && setVersions(v));
    return () => {
      live = false;
    };
  }, [open, changes.root, changes.mergeBase, file, drafting]);

  useEffect(() => {
    if (open) row.current?.scrollIntoView({ block: "nearest" });
  }, [open]);

  useScrollToSpot(row, following && spot && versions ? `${spot.key} ${versions.new.length}` : undefined);

  async function comment(c: Parameters<typeof commentMessage>[1]) {
    try {
      toast.success(await TerminalService.Send(tab.id, commentMessage(file.path, c)));
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <section ref={row} className="border-b">
      <div className="bg-background sticky top-0 z-20 flex items-center gap-1 pr-1">
        <button
          type="button"
          aria-expanded={open}
          onClick={() => changedFile.set(open ? null : file.path)}
          title={file.path}
          className="hover:bg-accent flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-left text-xs"
        >
          <ChevronRightIcon className={cn("size-3.5 shrink-0 transition-transform motion-reduce:transition-none", open && "rotate-90")} />
          <span className="grid min-w-0">
            <span className="truncate font-mono">{file.path.slice(slash + 1)}</span>
            {slash > 0 && <span className="text-muted-foreground truncate font-mono">{file.path.slice(0, slash)}</span>}
          </span>
          <span className="ml-auto grid shrink-0 justify-items-end">
            {file.binary ? (
              <span>Binary</span>
            ) : (
              <span className="font-mono">
                <span className="text-success">+{file.additions}</span> <span className="text-danger">−{file.deletions}</span>
              </span>
            )}
            <span className={cn("text-muted-foreground", now && "text-link font-medium")}>
              {file.status === "deleted" ? "Deleted" : now ? "Now" : relativeTime(modified)}
            </span>
          </span>
        </button>
        {file.status !== "deleted" && (
          <OpenInEditor root={changes.root} path={file.path} />
        )}
      </div>
      {open &&
        (!versions ? (
          <LoadingIcon className="text-muted-foreground m-3 animate-spin" />
        ) : versions.error ? (
          <p className="text-muted-foreground px-3 pb-3 text-xs">{versions.error}</p>
        ) : (
          <CodeDiff
            path={file.path}
            original={versions.old}
            modified={versions.new}
            comments={[]}
            threads={[]}
            includedThreads={none}
            editable={!!tab.agent}
            activeId={null}
            action="Send to the agent"
            spot={spot}
            onDrafting={setDrafting}
            onAdd={(c) => void comment(c)}
            onRemove={() => {}}
            onSelect={() => {}}
            onToggleThread={() => {}}
          />
        ))}
    </section>
  );
}

const none = new Set<string>();
