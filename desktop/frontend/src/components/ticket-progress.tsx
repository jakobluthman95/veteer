import { useEffect, useState } from "react";
import { Browser } from "@wailsio/runtime";
import { toast } from "sonner";
import { AttentionIcon, BranchIcon, CheckIcon, CodeReviewIcon, EditIcon, MergedIcon, PersonCheckIcon, PullRequestIcon, type Icon } from "@/components/icons";
import { Pill } from "@/components/ticket-pills";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { errorMessage, TicketService, type RepoStatus, type Ticket, type TicketProgress } from "@/lib/api";
import { relativeTime } from "@/lib/format";
import { stageLook, type StageLook } from "@/lib/ticket-look";
import { cn } from "@/lib/utils";

const icons: Record<StageLook["icon"], Icon> = { work: BranchIcon, review: PersonCheckIcon, pull: PullRequestIcon, merged: MergedIcon };

/** The furthest step of the work on a ticket. A pull request opens in the browser. */
export function StagePill({ ticket, progress }: { ticket: Ticket; progress?: TicketProgress | null }) {
  const look = stageLook(ticket, progress);
  if (!look) return null;
  const pill = (
    <Pill color={look.color} icon={icons[look.icon]}>
      {look.text}
    </Pill>
  );
  const pull = look.pull;
  if (!pull?.url) return pill;
  return (
    <button type="button" className="rounded-full hover:brightness-110" title={`Open pull request #${pull.number} on GitHub`} onClick={() => void Browser.OpenURL(pull.url)}>
      {pill}
    </button>
  );
}

const files = (n: number) => (n === 1 ? "1 changed file" : `${n} changed files`);

export function ProgressPart({
  ticket,
  progress: p,
  problem,
  repos,
  onOpenCode,
}: {
  ticket: Ticket;
  progress?: TicketProgress | null;
  problem: string;
  repos: RepoStatus[];
  onOpenCode: (root: string) => void;
}) {
  const [picking, setPicking] = useState(false);
  const pull = p?.pull;
  const fromJira = !pull && ticket.pulls ? stageLook(ticket, null) : null;
  const reviewed = p?.reviewed ? String(p.reviewed) : "";
  const steps = [
    {
      name: "Changes",
      done: !!p && (p.commits > 0 || p.uncommitted > 0 || !!pull),
      detail: p ? [p.commits > 0 && (p.commits === 1 ? "1 commit" : `${p.commits} commits`), p.uncommitted > 0 && `${files(p.uncommitted)} not committed`].filter(Boolean).join(", ") : "",
    },
    { name: "Reviewed in Dogumentor", done: !!reviewed, detail: reviewed && relativeTime(reviewed) },
    {
      name: pull ? `Pull request #${pull.number}` : "Pull request",
      done: !!pull || !!fromJira,
      detail: pull
        ? pull.state === "open"
          ? pull.draft
            ? "Draft"
            : { approved: "Approved", changes: "Changes requested", required: "Waiting for review" }[pull.review] ?? "Open"
          : pull.state === "closed"
            ? "Closed without merging"
            : "Merged"
        : fromJira
          ? `${fromJira.text}, says Jira`
          : "",
      url: pull?.url,
    },
    {
      name: "Merged",
      done: pull?.state === "merged" || (!pull && ticket.pulls === "merged"),
      detail: pull?.state === "merged" ? `Into ${pull.base}${pull.merged ? `, ${relativeTime(String(pull.merged))}` : ""}` : "",
    },
  ];
  return (
    <section className="grid grid-cols-[minmax(0,1fr)] gap-2">
      <h2 className="text-muted-foreground text-xs font-semibold">Progress</h2>
      <ol className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
        {steps.map((s) => (
          <li key={s.name} className="flex min-w-0 items-start gap-2">
            <span className={cn("mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border", s.done && "bg-success text-background border-transparent")}>
              {s.done && <CheckIcon className="size-3" bold />}
            </span>
            <span className="grid min-w-0">
              {s.url ? (
                <button type="button" className="text-link truncate text-left hover:underline" onClick={() => void Browser.OpenURL(s.url!)}>
                  {s.name}
                </button>
              ) : (
                <span className={cn("truncate", !s.done && "text-muted-foreground")}>
                  {s.name}
                  <span className="sr-only">{s.done ? ", done" : ", not yet"}</span>
                </span>
              )}
              {s.detail && <span className="text-muted-foreground text-xs">{s.detail}</span>}
            </span>
          </li>
        ))}
      </ol>
      <div className="flex min-w-0 items-start gap-1">
        <span className="grid min-w-0 flex-1">
          <span className="flex min-w-0 items-center gap-2">
            <BranchIcon className="size-4 shrink-0" />
            <span className={cn("truncate", !p?.branch && "text-muted-foreground")} title={p?.branch}>
              {p?.branch || "No branch found"}
            </span>
          </span>
          {p?.branch && (
            <span className="text-muted-foreground truncate pl-6 text-xs">
              {p.project}
              {p.linked && ", picked by you"}
            </span>
          )}
        </span>
        {p?.dir && (
          <Button variant="ghost" size="icon-sm" aria-label="Review the changes" title="Review the changes" onClick={() => onOpenCode(p.dir)}>
            <CodeReviewIcon />
          </Button>
        )}
        <Button variant="ghost" size="icon-sm" aria-label="Pick the branch" title="Pick the branch" onClick={() => setPicking(true)}>
          <EditIcon />
        </Button>
      </div>
      {problem && !pull && (
        <p className="text-muted-foreground flex items-start gap-1.5 text-xs break-words">
          <AttentionIcon className="text-warning mt-0.5 size-3.5 shrink-0" />
          <span className="min-w-0">{problem}</span>
        </p>
      )}
      {picking && <BranchDialog ticket={ticket} progress={p} repos={repos} onClose={() => setPicking(false)} />}
    </section>
  );
}

function BranchDialog({ ticket, progress, repos, onClose }: { ticket: Ticket; progress?: TicketProgress | null; repos: RepoStatus[]; onClose: () => void }) {
  const [root, setRoot] = useState(progress?.root || (repos.length === 1 ? repos[0].path : ""));
  const [branch, setBranch] = useState(progress?.branch ?? "");
  const [branches, setBranches] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    let live = true;
    setBranches([]);
    if (root)
      void TicketService.LocalBranches(root)
        .then((b) => live && setBranches(b ?? []))
        .catch(() => null);
    return () => {
      live = false;
    };
  }, [root]);
  async function save(name: string) {
    setBusy(true);
    try {
      await TicketService.LinkBranch(ticket.key, root, name);
      onClose();
    } catch (err) {
      toast.error(errorMessage(err));
      setBusy(false);
    }
  }
  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Which branch is {ticket.key} worked on in?</DialogTitle>
          <DialogDescription>Dogumentor follows its changes, reviews and pull request.</DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (root && branch.trim()) void save(branch);
          }}
        >
          <div className="grid gap-1.5">
            <Label htmlFor="link-project">Project</Label>
            <Select value={root} onValueChange={setRoot}>
              <SelectTrigger id="link-project" className="w-full">
                <SelectValue placeholder="Pick a project" />
              </SelectTrigger>
              <SelectContent>
                {repos.map((r) => (
                  <SelectItem key={r.path} value={r.path}>
                    {r.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="link-branch">Branch</Label>
            <Input id="link-branch" list="link-branches" value={branch} onChange={(e) => setBranch(e.target.value)} spellCheck={false} autoComplete="off" className="font-mono text-xs" />
            <datalist id="link-branches">
              {branches.map((b) => (
                <option key={b} value={b} />
              ))}
            </datalist>
          </div>
          <DialogFooter>
            {progress?.linked && (
              <Button type="button" variant="ghost" className="mr-auto" disabled={busy} onClick={() => void save("")}>
                Find it for me
              </Button>
            )}
            <Button type="button" variant="ghost" disabled={busy} onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !root || !branch.trim()}>
              Use this branch
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
