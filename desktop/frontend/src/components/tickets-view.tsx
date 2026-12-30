import { useCallback, useEffect, useRef, useState, type MouseEvent } from "react";
import { Browser, Events } from "@wailsio/runtime";
import { toast } from "sonner";
import {
  AgentIcon,
  AttentionIcon,
  ChevronLeftIcon,
  CodeReviewIcon,
  DeleteIcon,
  DocIcon,
  LoadingIcon,
  MoreIcon,
  OpenExternalIcon,
  PlanIcon,
  RefreshIcon,
  SearchIcon,
  BranchIcon,
  JiraBoardIcon,
  SendIcon,
  SignInIcon,
  SignOutIcon,
  TerminalIcon,
  TicketsIcon,
} from "@/components/icons";
import { taskLabels, TicketSendDialog } from "@/components/ticket-send";
import { BacklogTools } from "@/components/ticket-backlog";
import { BoardDialog, pickingBoards } from "@/components/ticket-boards";
import { AllowDialog, AssignMe, LabelEditor, PointsFact, statusDots, StatusMenu } from "@/components/ticket-changes";
import { TicketPills } from "@/components/ticket-pills";
import { ProgressPart, StagePill } from "@/components/ticket-progress";
import { TerminalState } from "@/components/terminal-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@/components/ui/empty";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { errorMessage, TicketService, TicketTask, type RepoStatus, type Ticket, type TicketDetails, type FollowedBoard, type TicketProgress, type TicketRequest, type Tickets, type TicketTraces } from "@/lib/api";
import { dateTime, relativeTime } from "@/lib/format";
import { backlogMerged, backlogNarrow, backlogRows, backlogSort, narrowBacklog, pageOfRows, rereadInBacklog, useBacklog, useJiraSearch } from "@/lib/backlog";
import { filterTickets, groupTickets, isNarrowed, isTicketNumber, narrow, noFilter, noNarrow, sortTickets } from "@/lib/ticket-list";
import { openTicket, pickedTickets, ticketFilter, togglePicked, useFreshTickets, useSignIn, useTickets, useTicketView, useTracking } from "@/lib/tickets";
import { initials, isMerged, stageLook } from "@/lib/ticket-look";
import { useTerminals } from "@/lib/terminals";
import { agentStatus, terminalName } from "@/lib/terminal-look";
import { cn } from "@/lib/utils";

type Openers = {
  onOpenDoc: (rel: string) => void;
  onOpenCode: (root: string) => void;
  onOpenTerminal: (id: string) => void;
  /** Shows a terminal in the small window, on top of this page. */
  onPeek: (id: string) => void;
};

const when = (t: unknown) => (t ? String(t) : undefined);
const host = (url: string) => url.replace(/^https:\/\//, "");

const run = (what: Promise<unknown>) => void what.catch((err) => toast.error(errorMessage(err)));

export function TicketsHeader() {
  const data = useTickets();
  const site = data?.sites?.find((s) => s.id === data.site);
  return (
    <>
      <span className="text-sm font-medium">Tickets</span>
      {site && <span className="text-muted-foreground truncate text-sm">{host(site.url)}</span>}
      {data?.signedIn && (
        <div className="no-drag ml-auto flex items-center gap-1">
          <span className="text-muted-foreground mr-1 text-xs">{data.checking ? "Checking…" : data.checked ? `Checked ${relativeTime(when(data.checked))}` : ""}</span>
          <Button variant="ghost" size="icon-sm" aria-label="Check for changes" title="Check for changes" disabled={data.checking} onClick={() => run(TicketService.Refresh())}>
            {data.checking ? <LoadingIcon className="animate-spin" /> : <RefreshIcon />}
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label="Jira account" title="Jira account">
                <MoreIcon />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-60">
              {(data.sites ?? []).length > 1 && (
                <>
                  {(data.sites ?? []).map((s) => (
                    <DropdownMenuItem key={s.id} disabled={s.id === data.site} onSelect={() => run(TicketService.UseSite(s.id))}>
                      {s.id === data.site ? `${host(s.url)} (shown)` : host(s.url)}
                    </DropdownMenuItem>
                  ))}
                  <DropdownMenuSeparator />
                </>
              )}
              <DropdownMenuItem onSelect={() => pickingBoards.set(true)}>
                <JiraBoardIcon />
                Boards…
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => run(TicketService.SignOut())}>
                <SignOutIcon />
                Sign out of Jira
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}
    </>
  );
}

export function TicketsView({ repos, onAddRepo, ...openers }: { repos: RepoStatus[]; onAddRepo: () => void } & Openers) {
  const data = useTickets();
  useFreshTickets(data);
  useTracking(!!data?.signedIn);
  const view = useTicketView(data);
  const picking = pickingBoards.use();
  const open = openTicket.use();
  const [sending, setSending] = useState<{ tickets: Ticket[]; task: TicketTask } | null>(null);

  if (!data?.loaded)
    return (
      <div role="status" aria-label="Loading" className="flex flex-1 items-center justify-center">
        <LoadingIcon className="text-muted-foreground animate-spin" />
      </div>
    );
  if (!data.signedIn) return <SignIn waiting={data.signingIn} error={data.error} />;
  return (
    <>
      {open ? (
        <TicketPage key={open} ticketKey={open} data={data} repos={repos} onSend={(t, task) => setSending({ tickets: [t], task })} {...openers} />
      ) : (
        <Overview
          key={view.kind + view.board}
          data={data}
          kind={view.kind}
          board={view.followed}
          onSend={(tickets) => setSending({ tickets, task: TicketTask.Investigate })}
          onPeek={openers.onPeek}
        />
      )}
      <AllowDialog signingIn={data.signingIn} />
      {picking && <BoardDialog followed={data.boards ?? []} />}
      {sending && (
        <TicketSendDialog
          tickets={sending.tickets}
          task={sending.task}
          repos={repos}
          onAddRepo={onAddRepo}
          onClose={() => setSending(null)}
          onOpenTerminal={(id) => {
            setSending(null);
            openers.onOpenTerminal(id);
          }}
          onPeek={openers.onPeek}
        />
      )}
    </>
  );
}

function SignIn({ waiting, error }: { waiting: boolean; error: string }) {
  const { busy, signIn } = useSignIn();
  return (
    <Empty className="flex-1">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          <TicketsIcon />
        </EmptyMedia>
        <EmptyTitle>See your Jira tickets here</EmptyTitle>
        <EmptyDescription>
          Read the tickets assigned to you, and send them to an agent to investigate, plan or work on. Dogumentor only asks to read, and keeps the login in your system keychain.
        </EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        {waiting ? (
          <>
            <p role="status" className="flex items-center gap-2 text-sm">
              <LoadingIcon className="animate-spin" />
              Finish the sign-in in your browser
            </p>
            <Button size="sm" variant="outline" onClick={() => run(TicketService.CancelSignIn())}>
              Cancel
            </Button>
          </>
        ) : (
          <Button size="sm" onClick={() => void signIn()} disabled={busy}>
            <SignInIcon />
            Sign in with Atlassian
          </Button>
        )}
        {error && !waiting && <Problem text={error} />}
      </EmptyContent>
    </Empty>
  );
}

function Problem({ text }: { text: string }) {
  return (
    <p role="alert" className="flex items-start gap-2 text-left text-sm">
      <AttentionIcon className="text-warning mt-0.5 size-4 shrink-0" />
      {text}
    </p>
  );
}

type Shown = { data: Tickets; board?: FollowedBoard; onPeek: (id: string) => void };

/** Where the list was scrolled to, for coming back from a ticket. */
let scrolled = { view: "", top: 0 };

function Overview({ data, kind, board, onSend, onPeek }: Shown & { kind: string; onSend: (tickets: Ticket[]) => void }) {
  const picked = pickedTickets.use();
  const place = `${data.site} ${kind} ${board?.id ?? 0}`;
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {picked.length > 0 && (
        <div role="region" aria-label="Selected tickets" className="bg-muted/40 flex items-center gap-2 border-b px-6 py-2 text-sm">
          <span aria-live="polite">{picked.length === 1 ? "1 ticket selected" : `${picked.length} tickets selected`}</span>
          <Button size="sm" className="ml-auto" onClick={() => onSend(picked)}>
            <SendIcon />
            Send to agent
          </Button>
          <Button size="sm" variant="ghost" onClick={() => pickedTickets.set([])}>
            Clear
          </Button>
        </div>
      )}
      <div
        ref={(el) => {
          if (el && scrolled.view === place) el.scrollTop = scrolled.top;
        }}
        onScroll={(e) => (scrolled = { view: place, top: e.currentTarget.scrollTop })}
        className="min-h-0 flex-1 overflow-y-auto px-6 py-5"
      >
        <div className="mx-auto grid max-w-5xl grid-cols-[minmax(0,1fr)] gap-6">
          {data.error && <Problem text={data.error} />}
          {board?.error && <Problem text={`Couldn't read ${board.name}: ${board.error}`} />}
          {kind === "backlog" && board ? <Backlog data={data} board={board} onPeek={onPeek} /> : <Groups data={data} board={board} onPeek={onPeek} />}
        </div>
      </div>
    </div>
  );
}

function Nothing({ icon, title, text, action }: { icon: React.ReactNode; title: string; text: string; action?: React.ReactNode }) {
  return (
    <Empty>
      <EmptyHeader>
        <EmptyMedia variant="icon">{icon}</EmptyMedia>
        <EmptyTitle>{title}</EmptyTitle>
        <EmptyDescription>{text}</EmptyDescription>
      </EmptyHeader>
      {action && <EmptyContent>{action}</EmptyContent>}
    </Empty>
  );
}

const day = (t: unknown) => new Date(String(t)).toLocaleDateString(undefined, { day: "numeric", month: "short" });

/** The user's own tickets, or what's on a board now, by status. */
function Groups({ data, board, onPeek }: Shown) {
  const filter = ticketFilter.use();
  const tickets = (board ? board.tickets : data.tickets) ?? [];
  const more = board ? board.more : data.more;
  const shown = filterTickets(tickets, filter);
  const sprints = board?.sprints ?? [];
  return (
    <>
      {board && (
        <header className="grid gap-1">
          <h1 className="text-lg font-semibold">{sprints.length > 0 ? sprints.map((s) => s.name).join(", ") : board.name}</h1>
          {sprints.map((s) => (
            <p key={s.id} className="text-muted-foreground text-sm">
              {[s.ends && `Ends ${day(s.ends)}`, s.goal].filter(Boolean).join(" · ")}
            </p>
          ))}
        </header>
      )}
      {more && <p className="text-muted-foreground text-sm">There are more tickets than fit here. The first ones are shown.</p>}
      {shown.length === 0 &&
        (tickets.length > 0 ? (
          <Nothing
            icon={<SearchIcon />}
            title="No tickets match"
            text="Change the search or the filters in the sidebar."
            action={
              <Button size="sm" variant="outline" onClick={() => ticketFilter.set(noFilter)}>
                Show all
              </Button>
            }
          />
        ) : board ? (
          <Nothing icon={<JiraBoardIcon />} title={board.type === "scrum" && sprints.length === 0 ? "No sprint is going on" : "Nothing on the board"} text="The tickets show up here once the board has some." />
        ) : (
          <Nothing icon={<TicketsIcon />} title={data.checked ? "No open tickets" : "No tickets yet"} text={data.checked ? "Nothing in Jira is assigned to you right now." : "They show up here once Jira has answered."} />
        ))}
      {groupTickets(shown).map((g) => (
        <section key={g.status} aria-label={g.status} className="grid grid-cols-[minmax(0,1fr)] gap-2">
          <h2 className="flex items-center gap-2 text-sm font-semibold">
            <span aria-hidden="true" className={cn("size-2 rounded-full", statusDots[g.category] ?? "bg-muted-foreground")} />
            {g.status}
            <span className="text-muted-foreground font-normal tabular-nums">{g.tickets.length}</span>
          </h2>
          <Rows tickets={g.tickets} data={data} people={!!board} onPeek={onPeek} />
        </section>
      ))}
    </>
  );
}

/** A board's whole backlog, in Jira's order until the user picks another. */
function Backlog({ data, board, onPeek }: Shown & { board: FollowedBoard }) {
  const { kept, error, busy, retry } = useBacklog(data.site, board.id, String(data.checked));
  const wanted = backlogNarrow.use();
  const sort = backlogSort.use();
  const rows = backlogRows.use();
  const withMerged = backlogMerged.use();
  const all = kept?.tickets ?? [];
  const query = wanted.query.trim();
  const cut = !!kept?.complete && all.length < kept.total;
  const matching = narrow(all, wanted);
  // Someone who types a ticket's number wants that ticket, finished or not.
  const byNumber = isTicketNumber(query);
  const merged = (t: Ticket) => isMerged(t, data.progress?.[t.key]);
  const open = all.filter((t) => t.category !== "Done" && (withMerged || !merged(t)));
  const listed = byNumber ? matching : matching.filter((t) => open.includes(t));
  const mergedCount = matching.filter((t) => t.category !== "Done" && merged(t)).length;
  const total = (kept?.total ?? 0) - (all.length - open.length);
  // A ticket number can be one outside the backlog.
  const elsewhere = useJiraSearch(board.id, kept?.complete && query && (cut || (byNumber && narrow(all, { ...noNarrow, query }).length === 0)) ? query : "");
  const extra = narrow(elsewhere.tickets, { ...wanted, query: "" }).filter((t) => !listed.some((x) => x.key === t.key));
  const shown = sortTickets([...listed, ...extra], sort);
  const narrowed = isNarrowed(wanted);
  const waiting = busy || elsewhere.looking;
  return (
    <>
      <header className="flex items-baseline gap-2">
        <h1 className="text-lg font-semibold">{board.name}: backlog</h1>
        <span role="status" className="text-muted-foreground flex items-center gap-2 text-sm tabular-nums">
          {kept && (narrowed ? `${shown.length} of ${total}` : `${total} open`)}
          {waiting && <LoadingIcon className="size-4 animate-spin self-center" aria-label="Reading" />}
        </span>
      </header>
      {kept && <BacklogTools tickets={open} merged={byNumber ? 0 : mergedCount} />}
      {error && (
        <div className="grid justify-items-start gap-2">
          <Problem text={error} />
          <Button size="sm" variant="outline" onClick={retry}>
            Try again
          </Button>
        </div>
      )}
      {cut && <p className="text-muted-foreground text-sm">Filters and sorting cover the first {all.length} tickets. The search asks Jira about the rest.</p>}
      {kept && shown.length === 0 && !waiting && !error && (
        <Nothing
          icon={narrowed ? <SearchIcon /> : <JiraBoardIcon />}
          title={narrowed ? "No tickets match" : "The backlog is empty"}
          text={narrowed ? (mergedCount > 0 && !withMerged ? "Some that do are merged already, and hidden." : "Change the search or the filters.") : "Nothing is waiting for a sprint."}
          action={
            narrowed && (
              <Button size="sm" variant="outline" onClick={() => narrowBacklog(noNarrow)}>
                Show all
              </Button>
            )
          }
        />
      )}
      {shown.length > 0 && <Rows tickets={shown.slice(0, rows)} data={data} people showStatus onPeek={onPeek} onChanged={(t) => void rereadInBacklog(t.key).catch(() => null)} />}
      {shown.length > rows && (
        <Button variant="outline" className="justify-self-center" onClick={() => backlogRows.set(rows + pageOfRows)}>
          Show more
        </Button>
      )}
    </>
  );
}

type RowsProps = { tickets: Ticket[]; data: Tickets; people?: boolean; showStatus?: boolean; onPeek: (id: string) => void; onChanged?: (t: Ticket) => void };

function Rows({ tickets, data, ...rest }: RowsProps) {
  const picked = pickedTickets.use();
  const sent = data.sent ?? [];
  return (
    <ul className="bg-card divide-y overflow-hidden rounded-lg border">
      {tickets.map((t) => (
        <Row key={t.key} ticket={t} data={data} picked={picked.some((p) => p.key === t.key)} sent={sent.find((s) => s.keys?.includes(t.key))} {...rest} />
      ))}
    </ul>
  );
}

function Row({ ticket: t, data, picked, sent, people, showStatus, onPeek, onChanged }: Omit<RowsProps, "tickets"> & { ticket: Ticket; picked: boolean; sent?: TicketRequest }) {
  const { tabs } = useTerminals();
  const progress = data.progress?.[t.key];
  const running = !!sent?.terminal && tabs.some((x) => x.id === sent.terminal && !x.ended);
  const stage = stageLook(t, progress);
  return (
    <li className={cn("hover:bg-accent/50 flex items-start gap-3 px-4", picked && "bg-accent/40")}>
      <Checkbox className="mt-4" checked={picked} onCheckedChange={(v) => togglePicked(t, v === true)} aria-label={`Select ${t.key}`} />
      <button type="button" onClick={() => openTicket.set(t.key)} className="grid min-w-0 flex-1 grid-cols-[minmax(0,1fr)] gap-2 py-3.5 text-left">
        <span className="truncate text-sm font-medium" title={t.summary}>
          {t.summary}
        </span>
        <span className="flex flex-wrap items-center gap-1.5">
          <span className="text-muted-foreground mr-1 font-mono text-xs">{t.key}</span>
          {showStatus && t.category !== "To Do" && <Badge variant="secondary">{t.status}</Badge>}
          <TicketPills ticket={t} most={3} />
          {t.parent?.summary && (
            <span className="text-muted-foreground max-w-56 truncate text-xs" title={`${t.parent.key} ${t.parent.summary}`}>
              in {t.parent.summary}
            </span>
          )}
        </span>
      </button>
      <div className="grid shrink-0 justify-items-end gap-2 py-3.5">
        <span className="text-muted-foreground flex items-center gap-2 text-xs leading-5">
          <span title="Last changed in Jira">{relativeTime(when(t.updated))}</span>
          {people && t.assignee && (
            <Tooltip>
              <TooltipTrigger asChild>
                <span className="bg-foreground/10 text-foreground inline-flex h-5 min-w-5 items-center justify-center rounded-full px-1 text-[0.625rem] font-medium">
                  <span aria-hidden="true">{initials(t.assignee)}</span>
                  <span className="sr-only">Assigned to {t.assignee}</span>
                </span>
              </TooltipTrigger>
              <TooltipContent>{t.assignee}</TooltipContent>
            </Tooltip>
          )}
        </span>
        <span className="flex items-center gap-1.5">
          {people && !t.assigneeId && t.category !== "Done" && <AssignMe ticket={t} mayWrite={data.mayWrite} onChanged={() => onChanged?.(t)} />}
          <StagePill ticket={t} progress={progress} />
          {sent && (running || !stage) && <SentPill sent={sent} onPeek={onPeek} />}
        </span>
      </div>
    </li>
  );
}

/** What an agent was asked to do with a ticket and, while its terminal is open, how that goes. */
function SentPill({ sent, onPeek }: { sent: TicketRequest; onPeek: (id: string) => void }) {
  const { tabs } = useTerminals();
  const tab = sent.terminal ? tabs.find((t) => t.id === sent.terminal && !t.ended) : undefined;
  const task = taskLabels[sent.task] ?? sent.task;
  const about = `${[sent.agent, sent.project].filter(Boolean).join(", ")}, ${relativeTime(when(sent.created))}`;
  if (!tab)
    return (
      <Badge variant="secondary" title={about}>
        <AgentIcon />
        Sent: {task}
      </Badge>
    );
  return (
    <Button size="xs" variant="outline" className="h-5" title={`Show the agent (${about})`} onClick={() => onPeek(tab.id)}>
      <AgentIcon />
      {task}
      <span aria-hidden="true" className="text-muted-foreground">·</span>
      {agentStatus(tab).text ? <TerminalState tab={tab} /> : <span className="text-muted-foreground">Show</span>}
    </Button>
  );
}

function openLinks(e: MouseEvent<HTMLElement>) {
  const a = (e.target as HTMLElement).closest("a");
  if (!a) return;
  e.preventDefault();
  const href = a.getAttribute("href") ?? "";
  if (/^(https?|mailto):/i.test(href)) void Browser.OpenURL(href);
}

function TicketPage({ ticketKey, data, repos, onSend, onOpenDoc, onOpenCode, onOpenTerminal }: { ticketKey: string; data: Tickets; repos: RepoStatus[]; onSend: (t: Ticket, task: TicketTask) => void } & Omit<Openers, "onPeek">) {
  const [details, setDetails] = useState<TicketDetails | null>(null);
  const [error, setError] = useState("");
  const [traces, setTraces] = useState<TicketTraces | null>(null);
  const page = useRef<HTMLDivElement>(null);

  const read = useCallback(() => {
    setError("");
    TicketService.Ticket(ticketKey)
      .then(setDetails)
      .catch((err) => setError(errorMessage(err)));
  }, [ticketKey]);
  useEffect(() => {
    page.current?.focus();
    read();
    const look = () => void TicketService.Traces(ticketKey).then(setTraces).catch(() => null);
    look();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const later = () => {
      clearTimeout(timer);
      timer = setTimeout(look, 500);
    };
    const offs = [Events.On("tickets:changed", later), Events.On("docs:tree", later)];
    return () => {
      clearTimeout(timer);
      offs.forEach((off) => off());
    };
  }, [ticketKey, read]);

  const issue = details?.issue;
  return (
    <div ref={page} tabIndex={-1} role="region" aria-label={ticketKey} className="@container min-h-0 flex-1 overflow-y-auto outline-none">
      <div className="mx-auto grid max-w-5xl grid-cols-[minmax(0,1fr)] gap-5 px-6 py-5">
        <Button variant="ghost" size="sm" className="-ml-2 justify-self-start" onClick={() => openTicket.set(null)}>
          <ChevronLeftIcon />
          All tickets
        </Button>
        {error && (
          <div className="grid justify-items-start gap-2">
            <Problem text={error} />
            <Button size="sm" variant="outline" onClick={read}>
              Try again
            </Button>
          </div>
        )}
        {!issue && !error && (
          <div role="status" className="text-muted-foreground flex items-center gap-2 text-sm">
            <LoadingIcon className="animate-spin" />
            Reading {ticketKey}…
          </div>
        )}
        {issue && (
          <>
            <header className="grid gap-3">
              <div className="grid gap-1">
                <span className="text-muted-foreground font-mono text-xs">{issue.key}</span>
                <h1 className="text-xl font-semibold text-balance">{issue.summary}</h1>
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                <StatusMenu ticket={issue} mayWrite={data.mayWrite} onChanged={read} />
                <LabelEditor ticket={issue} mayWrite={data.mayWrite} onChanged={read} />
              </div>
              <div className="flex flex-wrap gap-2">
                <Button size="sm" onClick={() => onSend(issue, TicketTask.Investigate)}>
                  <SearchIcon />
                  Investigate
                </Button>
                <Button size="sm" variant="outline" onClick={() => onSend(issue, TicketTask.Plan)}>
                  <PlanIcon />
                  Plan
                </Button>
                <Button size="sm" variant="outline" onClick={() => onSend(issue, TicketTask.Work)}>
                  <AgentIcon />
                  Work on it
                </Button>
                <Button size="sm" variant="ghost" onClick={() => void Browser.OpenURL(issue.url)}>
                  <OpenExternalIcon />
                  Open in Jira
                </Button>
              </div>
              <p className="text-muted-foreground text-xs">You pick the project and the agent first, and see what will happen before anything starts.</p>
            </header>
            <div className="grid grid-cols-[minmax(0,1fr)] gap-8 @4xl:grid-cols-[minmax(0,1fr)_16rem]">
              <div className="grid min-w-0 content-start gap-8" onClick={openLinks}>
                <section aria-label="Description">
                  {details.description ? (
                    <div className="doc-prose prose prose-sm prose-neutral dark:prose-invert max-w-none" dangerouslySetInnerHTML={{ __html: details.description }} />
                  ) : (
                    <p className="text-muted-foreground text-sm">No description.</p>
                  )}
                </section>
                <section className="grid gap-4">
                  <h2 className="text-sm font-semibold">
                    Comments <span className="text-muted-foreground font-normal tabular-nums">{issue.commentCount}</span>
                  </h2>
                  {issue.commentsError && <Problem text={issue.commentsError} />}
                  {issue.commentCount > (details.comments ?? []).length && (
                    <p className="text-muted-foreground text-xs">The latest {(details.comments ?? []).length} are shown.</p>
                  )}
                  {(details.comments ?? []).map((c, i) => (
                    <article key={i} aria-label={`Comment by ${c.author}`} className="grid min-w-0 gap-1 border-l-2 pl-3">
                      <span className="text-xs">
                        <b className="font-medium">{c.author}</b>{" "}
                        {c.created && <span className="text-muted-foreground">{dateTime(String(c.created))}</span>}
                      </span>
                      <div className="doc-prose prose prose-sm prose-neutral dark:prose-invert max-w-none" dangerouslySetInnerHTML={{ __html: c.html }} />
                    </article>
                  ))}
                </section>
              </div>
              <aside aria-label="About this ticket" className="grid content-start gap-5 text-sm">
                <dl className="grid gap-2">
                  <Fact name="Reporter" value={issue.reporter} />
                  {issue.assignee ? (
                    <Fact name="Assignee" value={issue.assignee} />
                  ) : (
                    <div className="flex items-center justify-between gap-3">
                      <dt className="text-muted-foreground">Assignee</dt>
                      <dd>
                        <AssignMe ticket={issue} mayWrite={data.mayWrite} onChanged={read} />
                      </dd>
                    </div>
                  )}
                  {details.hasPoints && <PointsFact ticket={issue} mayWrite={data.mayWrite} onChanged={read} completed={false} />}
                  {details.hasCompleted && <PointsFact ticket={issue} mayWrite={data.mayWrite} onChanged={read} completed />}
                  <Fact name="Due" value={issue.due} />
                  <Fact name="Updated" value={relativeTime(when(issue.updated))} />
                </dl>
                <ProgressPart ticket={issue} progress={data.progress?.[issue.key]} problem={data.githubProblem} repos={repos} onOpenCode={onOpenCode} />
                {(issue.parent || (issue.links ?? []).length > 0) && (
                  <Part title="Related tickets">
                    {[...(issue.parent ? [issue.parent] : []), ...(issue.links ?? [])].map((l) => (
                      <Item key={l.relation + l.key} label={`${l.key} ${l.summary}`} detail={[l.relation, l.status].filter(Boolean).join(" · ")} onClick={() => openTicket.set(l.key)} />
                    ))}
                  </Part>
                )}
                {traces && <Traces traces={traces} progress={data.progress?.[issue.key]} onOpenDoc={onOpenDoc} onOpenCode={onOpenCode} onOpenTerminal={onOpenTerminal} />}
              </aside>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

function Fact({ name, value }: { name: string; value: string }) {
  if (!value) return null;
  return (
    <div className="flex justify-between gap-3">
      <dt className="text-muted-foreground">{name}</dt>
      <dd className="truncate text-right">{value}</dd>
    </div>
  );
}

function Part({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="grid grid-cols-[minmax(0,1fr)] gap-1">
      <h2 className="text-muted-foreground text-xs font-semibold">{title}</h2>
      {children}
    </section>
  );
}

function Item({ icon, label, detail, onClick }: { icon?: React.ReactNode; label: string; detail?: string; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} title={label} className="hover:bg-accent -mx-2 flex min-w-0 items-start gap-2 rounded-md px-2 py-1 text-left [&_svg]:mt-0.5 [&_svg]:size-4 [&_svg]:shrink-0">
      {icon}
      <span className="grid min-w-0">
        <span className="truncate">{label}</span>
        {detail && <span className="text-muted-foreground truncate text-xs">{detail}</span>}
      </span>
    </button>
  );
}

function Traces({ traces, progress, onOpenDoc, onOpenCode, onOpenTerminal }: { traces: TicketTraces; progress?: TicketProgress | null } & Omit<Openers, "onPeek">) {
  const { tabs, options } = useTerminals();
  const terminals = (traces.terminals ?? []).flatMap((id) => tabs.find((t) => t.id === id) ?? []);
  const [removing, setRemoving] = useState("");
  const branches = (traces.branches ?? []).filter((b) => b.branch !== progress?.branch || b.project !== progress.project);
  async function remove(dir: string) {
    setRemoving(dir);
    try {
      await TicketService.RemoveWorktree(dir);
      toast.success("Removed the worktree. Its branch is still there.");
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setRemoving("");
    }
  }
  return (
    <>
      {terminals.length > 0 && (
        <Part title="Terminals">
          {terminals.map((t) => (
            <Item key={t.id} icon={<TerminalIcon />} label={terminalName(t, options?.home ?? "")} onClick={() => onOpenTerminal(t.id)} />
          ))}
        </Part>
      )}
      {(traces.docs ?? []).length > 0 && (
        <Part title="Docs">
          {(traces.docs ?? []).map((d) => (
            <Item key={d.rel} icon={<DocIcon />} label={d.title || d.rel} detail={d.summary} onClick={() => onOpenDoc(d.rel)} />
          ))}
        </Part>
      )}
      {branches.length > 0 && (
        <Part title={progress?.branch ? "Other branches" : "Branches"}>
          {branches.map((b) => (
            <div key={b.project + b.branch} className="flex min-w-0 items-start gap-2 py-1">
              <BranchIcon className="mt-0.5 size-4 shrink-0" />
              <span className="grid min-w-0">
                <span className="truncate" title={b.branch}>
                  {b.branch}
                </span>
                <span className="text-muted-foreground truncate text-xs">{b.project}</span>
              </span>
            </div>
          ))}
        </Part>
      )}
      {(traces.sent ?? []).length > 0 && (
        <Part title="Sent to agents">
          {(traces.sent ?? []).map((s) => (
            <div key={s.id} className="flex items-start gap-1">
              <div className="grid min-w-0 flex-1 py-1">
                <span className="truncate">{[taskLabels[s.task] ?? s.task, s.agent].filter(Boolean).join(" · ")}</span>
                <span className="text-muted-foreground truncate text-xs" title={s.dir}>
                  {s.project} · {relativeTime(when(s.created))}
                </span>
              </div>
              {s.worktree && (
                <>
                  <Button variant="ghost" size="icon-sm" aria-label="Review the worktree's changes" title="Review the changes" onClick={() => onOpenCode(s.dir)}>
                    <CodeReviewIcon />
                  </Button>
                  <Button variant="ghost" size="icon-sm" aria-label="Remove the worktree" title="Remove the worktree (keeps the branch)" disabled={removing === s.dir} onClick={() => void remove(s.dir)}>
                    <DeleteIcon />
                  </Button>
                </>
              )}
            </div>
          ))}
        </Part>
      )}
    </>
  );
}
