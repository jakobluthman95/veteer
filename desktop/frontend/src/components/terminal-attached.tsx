import { AttachImageIcon, CodeFileIcon, CrossIcon, DocIcon, WhiteboardIcon } from "@/components/icons";
import { liveTerminal, type TerminalTab } from "@/lib/terminals";
import { cn } from "@/lib/utils";

const looks = {
  doc: { Icon: DocIcon, pill: "border-link/40 bg-link/10", icon: "text-link" },
  board: { Icon: WhiteboardIcon, pill: "border-info/40 bg-info/10", icon: "text-info" },
  image: { Icon: AttachImageIcon, pill: "border-success/40 bg-success/10", icon: "text-success" },
  file: { Icon: CodeFileIcon, pill: "bg-secondary", icon: "text-muted-foreground" },
};

/** The docs, whiteboards and files that go with the next prompt. */
export function TerminalAttached({ tab, onRemoved }: { tab: TerminalTab; onRemoved?: () => void }) {
  return (
    <div className="flex max-h-20 flex-wrap items-center gap-1.5 overflow-y-auto">
      <span role="status" className="text-muted-foreground text-xs">
        With your next prompt:
      </span>
      <ul aria-label="With your next prompt" className="contents">
        {tab.attached.map((a) => {
          const { Icon, pill, icon } = looks[a.kind];
          const name = a.ref.split("/").pop()!;
          return (
            <li
              key={a.text}
              title={a.ref}
              className={cn("flex h-6 max-w-64 min-w-0 items-center gap-1 rounded-full border pr-0.5 pl-2 text-xs", pill)}
            >
              <Icon className={cn("size-3.5 shrink-0", icon)} />
              <span className="truncate font-medium">{name}</span>
              <button
                type="button"
                aria-label={`Remove ${name}`}
                title="Remove"
                className="text-muted-foreground hover:text-foreground hover:bg-foreground/10 flex size-5 shrink-0 items-center justify-center rounded-full"
                onClick={() => {
                  liveTerminal(tab.key)?.detach(a.text);
                  onRemoved?.();
                }}
              >
                <CrossIcon className="size-3" />
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
