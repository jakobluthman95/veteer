import type { CSSProperties, ReactNode } from "react";
import { BugIcon, DueIcon, EpicIcon, PointsIcon, PriorityHighIcon, PriorityLowIcon, PriorityMediumIcon, PriorityUrgentIcon, StoryIcon, SubtaskIcon, TagIcon, TaskIcon, type Icon } from "@/components/icons";
import type { Ticket } from "@/lib/api";
import type { ProjectColor } from "@/lib/project-color";
import { dueLook, labelColor, priorityColors, priorityLevel, typeColors, typeKind, type PriorityLevel, type TypeKind } from "@/lib/ticket-look";
import { cn } from "@/lib/utils";

const typeIcons: Record<TypeKind, Icon> = { bug: BugIcon, story: StoryIcon, epic: EpicIcon, subtask: SubtaskIcon, task: TaskIcon };
const priorityIcons: Record<PriorityLevel, Icon> = { urgent: PriorityUrgentIcon, high: PriorityHighIcon, medium: PriorityMediumIcon, low: PriorityLowIcon };

export function Pill({ color, icon: Glyph, name, title, action, children }: { color: ProjectColor | null; icon?: Icon; name?: string; title?: string; action?: ReactNode; children: ReactNode }) {
  return (
    <span
      title={title}
      className={cn("ticket-pill inline-flex h-5 max-w-48 shrink-0 items-center gap-1 rounded-full px-2 text-xs font-medium", color ? "project-tint" : "text-muted-foreground bg-foreground/7")}
      style={color ? ({ "--project-light": color.light, "--project-dark": color.dark } as CSSProperties) : undefined}
    >
      {Glyph && <Glyph className="size-3 shrink-0" />}
      {name && <span className="sr-only">{name} </span>}
      <span className="truncate">{children}</span>
      {action}
    </span>
  );
}

/** A ticket's type, priority, due date and labels. In a list, only the first labels are shown. */
export function TicketPills({ ticket: t, most = Infinity, action }: { ticket: Ticket; most?: number; action?: (label: string) => ReactNode }) {
  const labels = t.labels ?? [];
  const rest = labels.slice(most);
  const kind = typeKind(t.type);
  const level = priorityLevel(t.priority);
  const due = dueLook(t.due, t.category === "Done");
  return (
    <>
      {t.type && (
        <Pill color={typeColors[kind]} icon={typeIcons[kind]} name="Type">
          {t.type}
        </Pill>
      )}
      {t.priority && (
        <Pill color={priorityColors[level]} icon={priorityIcons[level]} name="Priority">
          {t.priority}
        </Pill>
      )}
      {due && (
        <Pill color={due.color} icon={DueIcon}>
          {due.text}
        </Pill>
      )}
      {t.points != null && (
        <Pill color={null} icon={PointsIcon} title="Story points">
          {t.points}
          <span className="sr-only"> story points</span>
        </Pill>
      )}
      {labels.slice(0, most).map((l) => (
        <Pill key={l} color={labelColor(l)} icon={TagIcon} name="Label" title={l} action={action?.(l)}>
          {l}
        </Pill>
      ))}
      {rest.length > 0 && (
        <Pill color={null} title={rest.join(", ")}>
          +{rest.length}
          <span className="sr-only"> more labels: {rest.join(", ")}</span>
        </Pill>
      )}
    </>
  );
}
