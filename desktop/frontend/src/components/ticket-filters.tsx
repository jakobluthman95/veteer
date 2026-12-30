import { AddIcon, AgentIcon, BacklogIcon, JiraBoardIcon, TicketsIcon } from "@/components/icons";
import { pickingBoards } from "@/components/ticket-boards";
import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarInput,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { relativeTime } from "@/lib/format";
import { groupTickets, hasBacklog, noFilter, noNarrow, people, uniqueProjects, type TicketFilter } from "@/lib/ticket-list";
import { narrowBacklog } from "@/lib/backlog";
import { openTicket, ticketFilter, ticketView, useTickets, useTicketView } from "@/lib/tickets";
import { taskLabels } from "@/components/ticket-send";

export function TicketFilters({ onShow }: { onShow: () => void }) {
  const data = useTickets();
  const filter = ticketFilter.use();
  const open = openTicket.use();
  const view = useTicketView(data);
  if (!data?.signedIn)
    return (
      <p className="text-muted-foreground px-4 py-2 text-xs">
        {data?.loaded ? "Sign in to Jira to see the tickets assigned to you." : ""}
      </p>
    );
  const boards = data.boards ?? [];
  const tickets = (view.kind === "mine" ? data.tickets : view.followed?.tickets) ?? [];
  const everyone = view.kind === "mine" ? [] : people(tickets);
  const free = tickets.filter((t) => !t.assigneeId).length;
  const projects = uniqueProjects(tickets);
  const sent = (data.sent ?? []).slice(0, 10);
  const choose = (change: Partial<TicketFilter>) => {
    ticketFilter.set({ ...filter, ...change });
    openTicket.set(null);
    onShow();
  };
  const show = (next: string) => {
    if (next !== ticketView.get()) narrowBacklog(noNarrow);
    ticketView.set(next);
    ticketFilter.set(noFilter);
    openTicket.set(null);
    onShow();
  };
  const place = (label: string, icon: React.ReactNode, next: string, active: boolean, count?: number) => (
    <SidebarMenuItem key={next}>
      <SidebarMenuButton isActive={active && !open} aria-current={active ? "page" : undefined} onClick={() => show(next)}>
        {icon}
        <span className="truncate">{label}</span>
        {count !== undefined && <span className="text-muted-foreground ml-auto text-xs tabular-nums">{count}</span>}
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
  const row = (label: string, count: number, active: boolean, change: Partial<TicketFilter>, key = label) => (
    <SidebarMenuItem key={key}>
      <SidebarMenuButton isActive={active && !open} aria-pressed={active} onClick={() => choose(change)}>
        <span className="truncate">{label}</span>
        <span className="text-muted-foreground ml-auto text-xs tabular-nums">{count}</span>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
  return (
    <>
      {view.kind !== "backlog" && <div className="px-2 pt-1">
        <SidebarInput
          placeholder="Search tickets…"
          aria-label="Search tickets"
          value={filter.query}
          onChange={(e) => choose({ query: e.target.value })}
        />
      </div>}
      <SidebarGroup>
        <SidebarGroupLabel>Show</SidebarGroupLabel>
        <SidebarGroupContent>
          <SidebarMenu>
            {place("My tickets", <TicketsIcon />, "mine", view.kind === "mine", (data.tickets ?? []).length)}
            {boards.flatMap((b) => [
              place(b.type === "kanban" ? b.name : `${b.name}: sprint`, <JiraBoardIcon />, `board:${b.id}`, view.kind === "board" && view.board === b.id, (b.tickets ?? []).length),
              ...(hasBacklog(b) ? [place(`${b.name}: backlog`, <BacklogIcon />, `backlog:${b.id}`, view.kind === "backlog" && view.board === b.id)] : []),
            ])}
            <SidebarMenuItem>
              <SidebarMenuButton className="text-muted-foreground" onClick={() => pickingBoards.set(true)}>
                <AddIcon />
                {boards.length > 0 ? "Boards…" : "Follow a board…"}
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
      {view.kind === "board" && (
        <SidebarGroup>
          <SidebarGroupLabel>Assignee</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {row("Everyone", tickets.length, !filter.person, { person: "" })}
              {row("Unassigned", free, filter.person === "none", { person: "none" })}
              {everyone.map((p) => row(p.name, p.count, filter.person === p.id, { person: p.id }, p.id))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      )}
      {view.kind !== "backlog" && (
      <SidebarGroup>
        <SidebarGroupLabel>Status</SidebarGroupLabel>
        <SidebarGroupContent>
          <SidebarMenu>
            {row(view.kind === "mine" ? "All open" : "All", tickets.length, !filter.status, { status: "" })}
            {groupTickets(tickets).map((g) => row(g.status, g.tickets.length, filter.status === g.status, { status: g.status }))}
          </SidebarMenu>
        </SidebarGroupContent>
      </SidebarGroup>
      )}
      {view.kind === "mine" && projects.length > 1 && (
        <SidebarGroup>
          <SidebarGroupLabel>Jira project</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {row("All projects", tickets.length, !filter.project, { project: "" })}
              {projects.map((p) => row(p, tickets.filter((t) => t.project === p).length, filter.project === p, { project: p }))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      )}
      {sent.length > 0 && (
        <SidebarGroup>
          <SidebarGroupLabel>Sent to agents</SidebarGroupLabel>
          <SidebarGroupContent>
            <SidebarMenu>
              {sent.map((s) => (
                <SidebarMenuItem key={s.id}>
                  <SidebarMenuButton
                    className="h-auto py-1.5"
                    title={s.dir}
                    onClick={() => {
                      openTicket.set(s.keys?.[0] ?? null);
                      onShow();
                    }}
                  >
                    {s.agent ? <AgentIcon /> : <TicketsIcon />}
                    <span className="grid min-w-0">
                      <span className="truncate">{(s.keys ?? []).join(", ")}</span>
                      <span className="text-muted-foreground truncate text-xs">
                        {taskLabels[s.task] ?? s.task} · {s.project} · {relativeTime(s.created as unknown as string)}
                      </span>
                    </span>
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>
      )}
    </>
  );
}
