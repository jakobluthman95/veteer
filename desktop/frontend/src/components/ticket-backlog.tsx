import { ChevronDownIcon, MergedIcon, SearchIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { Ticket } from "@/lib/api";
import { backlogMerged, backlogNarrow, backlogRows, backlogSort, narrowBacklog, pageOfRows } from "@/lib/backlog";
import { isNarrowed, narrowOptions, none, noNarrow, type NarrowBy, type SortBy } from "@/lib/ticket-list";
import { cn } from "@/lib/utils";

const sorts: Record<SortBy, string> = {
  rank: "Order in Jira",
  updated: "Last changed",
  created: "Newest",
  oldest: "Oldest",
  priority: "Priority",
  points: "Most story points",
  due: "Due first",
};

const filters: { by: NarrowBy; label: string; none: string }[] = [
  { by: "assignee", label: "Assignee", none: "Unassigned" },
  { by: "status", label: "Status", none: "No status" },
  { by: "type", label: "Type", none: "No type" },
  { by: "priority", label: "Priority", none: "No priority" },
  { by: "label", label: "Label", none: "No label" },
  { by: "epic", label: "Epic", none: "No epic" },
];

/** Search, filters and sorting for a backlog. */
export function BacklogTools({ tickets, merged }: { tickets: Ticket[]; merged: number }) {
  const now = backlogNarrow.use();
  const sort = backlogSort.use();
  const withMerged = backlogMerged.use();
  return (
    <div role="search" aria-label="Backlog" className="grid gap-2">
      <div className="flex gap-2">
        <div className="relative min-w-0 flex-1">
          <SearchIcon className="text-muted-foreground pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2" />
          <Input
            className="pl-8"
            aria-label="Search the backlog"
            placeholder="Search by title, number, label, epic or person"
            value={now.query}
            onChange={(e) => narrowBacklog({ query: e.target.value })}
          />
        </div>
        <Select
          value={sort in sorts ? sort : "rank"}
          onValueChange={(v) => {
            backlogSort.set(v as SortBy);
            backlogRows.set(pageOfRows);
          }}
        >
          <SelectTrigger aria-label="Sort by" className="w-60">
            <span className="flex min-w-0 gap-1">
              <span className="text-muted-foreground">Sort:</span>
              <SelectValue />
            </span>
          </SelectTrigger>
          <SelectContent>
            {Object.entries(sorts).map(([value, label]) => (
              <SelectItem key={value} value={value}>
                {label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <div className="flex flex-wrap items-center gap-1.5">
        {filters.map((f) => (
          <FilterMenu key={f.by} {...f} tickets={tickets} picked={now[f.by]} />
        ))}
        {merged > 0 && (
          <Button size="sm" variant={withMerged ? "secondary" : "outline"} aria-pressed={withMerged} title="Tickets whose pull request is merged, but that aren't done in Jira" onClick={() => backlogMerged.set(!withMerged)}>
            <MergedIcon />
            {withMerged ? "Merged shown" : `Show ${merged} merged`}
          </Button>
        )}
        {isNarrowed(now) && (
          <Button size="sm" variant="ghost" onClick={() => narrowBacklog(noNarrow)}>
            Clear
          </Button>
        )}
      </div>
    </div>
  );
}

function FilterMenu({ by, label, none: noneLabel, tickets, picked }: { by: NarrowBy; label: string; none: string; tickets: Ticket[]; picked: string[] }) {
  const options = narrowOptions(tickets, by);
  // What's picked stays in the menu when no ticket has it anymore.
  for (const value of picked) if (!options.some((o) => o.value === value)) options.push({ value, name: value, count: 0 });
  if (options.length < 2 && picked.length === 0) return null;
  const name = (o: { value: string; name: string }) => (o.value === none ? noneLabel : o.name);
  const first = options.find((o) => o.value === picked[0]);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button size="sm" variant={picked.length > 0 ? "secondary" : "outline"} className="max-w-64">
          <span className={cn("truncate", picked.length === 0 && "text-muted-foreground")}>
            {label}
            {first && `: ${name(first)}`}
            {picked.length > 1 && ` +${picked.length - 1}`}
          </span>
          <ChevronDownIcon />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="max-h-80 w-64 overflow-y-auto">
        {options.map((o) => (
          <DropdownMenuCheckboxItem
            key={o.value}
            checked={picked.includes(o.value)}
            onSelect={(e) => e.preventDefault()}
            onCheckedChange={(on) => narrowBacklog({ [by]: on ? [...picked, o.value] : picked.filter((v) => v !== o.value) })}
          >
            <span className="min-w-0 flex-1 truncate" title={name(o)}>
              {name(o)}
            </span>
            <span className="text-muted-foreground text-xs tabular-nums">{o.count}</span>
          </DropdownMenuCheckboxItem>
        ))}
        {picked.length > 0 && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem onSelect={() => narrowBacklog({ [by]: [] })}>Show all</DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
