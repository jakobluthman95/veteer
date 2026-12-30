import type { ComponentType } from "react";
import {
  BrowserIcon,
  CodeReviewIcon,
  DocsIcon,
  HelpIcon,
  PlanIcon,
  SettingsIcon,
  SetupIcon,
  TerminalIcon,
  TicketsIcon,
  WhiteboardIcon,
} from "@/components/icons";
import { preloadExcalidraw } from "@/lib/excalidraw";
import { draggedItem } from "@/lib/terminal-context";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

export type Section = "docs" | "reviews" | "code" | "boards" | "terminal" | "tickets" | "browser";

export const sections: {
  id: Section;
  label: string;
  hint?: string;
  icon: ComponentType<{ className?: string }>;
  key: string;
}[] = [
  { id: "docs", label: "Docs", icon: DocsIcon, key: "⌘1" },
  { id: "reviews", label: "Plan review", hint: "Plans and docs from your agents", icon: PlanIcon, key: "⌘2" },
  { id: "code", label: "Code review", hint: "Changes in your projects", icon: CodeReviewIcon, key: "⌘3" },
  { id: "boards", label: "Whiteboards", hint: "Drawings for you and your agents", icon: WhiteboardIcon, key: "⌘4" },
  { id: "terminal", label: "Terminal", icon: TerminalIcon, key: "⌘5" },
  { id: "tickets", label: "Tickets", hint: "Your tickets and boards in Jira", icon: TicketsIcon, key: "⌘6" },
  { id: "browser", label: "Browser", hint: "Look at your projects as they run", icon: BrowserIcon, key: "⌘7" },
];

type Props = {
  section: Section;
  onSection: (s: Section) => void;
  /** Shows the terminal, with the sidebar as it is, for something dragged to it. */
  onDragToTerminal: () => void;
  badges: Partial<Record<Section, number>>;
  badgeNotes?: Partial<Record<Section, string[]>>;
  page: "help" | "setup" | "settings" | null;
  setupProblems: number;
  onOpenPage: (page: "help" | "setup" | "settings") => void;
};

export function ActivityRail({ section, onSection, onDragToTerminal, badges, badgeNotes, page, setupProblems, onOpenPage }: Props) {
  return (
    <nav
      aria-label="Sections"
      className="drag-region flex w-13 shrink-0 flex-col items-center gap-1 border-r border-sidebar-border pt-12 pb-3"
    >
      {sections.map((s) => (
        <RailButton
          key={s.id}
          label={`${s.label} (${s.key})`}
          active={section === s.id && page === null}
          badge={badges[s.id]}
          notes={badgeNotes?.[s.id]}
          onClick={() => onSection(s.id)}
          onHover={s.id === "boards" ? preloadExcalidraw : undefined}
          onDragEnter={s.id === "terminal" ? () => draggedItem.get() && onDragToTerminal() : undefined}
        >
          <s.icon className="size-5" />
        </RailButton>
      ))}
      <div className="mt-auto flex flex-col items-center gap-1">
        <RailButton label="Setup" active={page === "setup"} dot={setupProblems > 0} onClick={() => onOpenPage("setup")}>
          <SetupIcon className="size-[18px]" />
        </RailButton>
        <RailButton label="Settings" active={page === "settings"} onClick={() => onOpenPage("settings")}>
          <SettingsIcon className="size-[18px]" />
        </RailButton>
        <RailButton label="Help" active={page === "help"} onClick={() => onOpenPage("help")}>
          <HelpIcon className="size-[18px]" />
        </RailButton>
      </div>
    </nav>
  );
}

function RailButton({
  label,
  active,
  badge,
  notes,
  dot,
  onClick,
  onHover,
  onDragEnter,
  children,
}: {
  label: string;
  active: boolean;
  badge?: number;
  notes?: string[];
  dot?: boolean;
  onClick: () => void;
  onHover?: () => void;
  onDragEnter?: () => void;
  children: React.ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          onClick={onClick}
          onPointerEnter={onHover}
          onFocus={onHover}
          onDragEnter={onDragEnter}
          aria-label={[label, ...(notes ?? [])].join(", ")}
          aria-current={active ? "page" : undefined}
          className={cn(
            "no-drag text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground relative flex size-9 items-center justify-center rounded-lg transition-colors",
            active && "bg-sidebar-accent text-sidebar-foreground",
          )}
        >
          {active && <span className="bg-link absolute top-1.5 bottom-1.5 -left-2 w-[3px] rounded-full" />}
          {children}
          {!!badge && (
            <span className="bg-primary text-primary-foreground absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-[10px] font-semibold">
              {badge > 9 ? "9+" : badge}
            </span>
          )}
          {dot && <span className="bg-destructive absolute top-1 right-1 size-2 rounded-full" />}
        </button>
      </TooltipTrigger>
      <TooltipContent side="right" className="grid">
        <span>{label}</span>
        {notes?.map((n) => (
          <span key={n} className="opacity-80">
            {n}
          </span>
        ))}
      </TooltipContent>
    </Tooltip>
  );
}
