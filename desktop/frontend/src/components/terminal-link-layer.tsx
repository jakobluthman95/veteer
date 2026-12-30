import { useEffect, useState } from "react";
import { Browser } from "@wailsio/runtime";
import { toast } from "sonner";
import { CodeReviewIcon, DocIcon, ImportIcon, OpenExternalIcon } from "@/components/icons";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { errorMessage, PRService, TerminalService, type TerminalLink } from "@/lib/api";
import { hoveredLink, onOpenLink } from "@/lib/terminal-links";
import { changedFile, changesOpen, followPausedIn, overviewOpen } from "@/lib/terminal-panels";
import { activeTerminal } from "@/lib/terminals";

type Props = {
  /** Whether the terminal has the main view, so its changes can show beside it. */
  full: boolean;
  onOpenDoc: (rel: string) => void;
  onOpenBoard: (ref: string) => void;
  onOpenCode: (root: string) => void;
};

/** What links in the terminals show and do. */
export function TerminalLinkLayer({ full, onOpenDoc, onOpenBoard, onOpenCode }: Props) {
  const [menu, setMenu] = useState<{ link: TerminalLink; x: number; y: number } | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(
    () =>
      onOpenLink(async (link, at, inEditor) => {
        const ask = () => {
          setMenu({ link, ...at });
          setOpen(true);
        };
        if (link.kind === "doc" && !inEditor) return onOpenDoc(link.ref);
        if (link.kind === "board" && !inEditor) return onOpenBoard(link.ref);
        if (link.kind === "ticket") return link.docs?.length === 1 ? onOpenDoc(link.docs[0].rel) : ask();
        if (link.kind === "pr") return ask();
        try {
          if (full && link.root && !inEditor) {
            const now = await TerminalService.Changes(link.root, false).catch(() => null);
            if (now?.files?.some((f) => f.path === link.file)) {
              overviewOpen.set(false);
              followPausedIn.set(activeTerminal());
              changedFile.set(link.file);
              changesOpen.set(true);
              return;
            }
          }
          await TerminalService.OpenFile(link.path, link.line);
        } catch (err) {
          toast.error(errorMessage(err));
        }
      }),
    [full, onOpenDoc, onOpenBoard],
  );

  async function review(link: TerminalLink) {
    if (link.worktree) return onOpenCode(link.worktree);
    const busy = toast.loading(`Importing ${link.repo}#${link.number}…`);
    try {
      const imp = await PRService.Import(`${link.repo}#${link.number}`);
      if (imp) onOpenCode(imp.worktree);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      toast.dismiss(busy);
    }
  }

  const link = menu?.link;
  return (
    <>
      <LinkCard hidden={open} full={full} />
      <DropdownMenu open={open} onOpenChange={setOpen}>
        <DropdownMenuTrigger asChild>
          <span aria-hidden="true" className="pointer-events-none fixed size-px" style={{ left: menu?.x ?? 0, top: menu?.y ?? 0 }} />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="max-w-96">
          {link?.kind === "ticket" && (
            <>
              <div className="text-muted-foreground px-2 py-1 text-xs">Docs about {link.title}</div>
              {(link.docs ?? []).map((d) => (
                <DropdownMenuItem key={d.rel} onSelect={() => onOpenDoc(d.rel)} title={d.rel}>
                  <DocIcon />
                  <span className="truncate">{d.title}</span>
                </DropdownMenuItem>
              ))}
            </>
          )}
          {link?.kind === "pr" && (
            <>
              <div className="text-muted-foreground truncate px-2 py-1 text-xs">
                {link.repo}#{link.number}
              </div>
              <DropdownMenuItem onSelect={() => void review(link)}>
                {link.worktree ? <CodeReviewIcon /> : <ImportIcon />}
                {link.worktree ? "Open in Code review" : "Import and review"}
              </DropdownMenuItem>
              <DropdownMenuItem onSelect={() => void Browser.OpenURL(`https://github.com/${link.repo}/issues/${link.number}`)}>
                <OpenExternalIcon />
                Open on GitHub
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  );
}

function LinkCard({ hidden, full }: { hidden: boolean; full: boolean }) {
  const hovered = hoveredLink.use();
  if (!hovered || hidden) return null;
  const { link, at } = hovered;
  const doc = link.docs?.[0];
  const [title, detail] =
    link.kind === "ticket"
      ? link.docs?.length === 1
        ? [doc!.title, doc!.summary]
        : [`${link.docs?.length} docs about ${link.title}`, (link.docs ?? []).map((d) => d.title).join(" · ")]
      : link.kind === "pr"
        ? [link.title || `${link.repo}#${link.number}`, link.title ? `${link.repo}#${link.number}` : ""]
        : link.kind === "file"
          ? [link.title + (link.line ? `, line ${link.line}` : ""), link.file || link.path]
          : [link.title, link.ref];
  const above = at.y > window.innerHeight - 160;
  return (
    <div
      role="status"
      className="bg-popover text-popover-foreground pointer-events-none fixed z-50 grid max-w-96 gap-1 rounded-lg border px-3 py-2 text-xs shadow-md"
      style={{ left: Math.max(8, Math.min(at.x, window.innerWidth - 392)), top: above ? undefined : at.y + 18, bottom: above ? window.innerHeight - at.y + 12 : undefined }}
    >
      <span className="truncate text-sm font-medium">{title}</span>
      {detail && <span className="text-muted-foreground line-clamp-3 [overflow-wrap:anywhere]">{detail}</span>}
      <span className="text-muted-foreground">
        {link.kind === "file" ? (full && link.root ? "⌘-click for its changes, ⇧⌘-click for your editor" : "⌘-click to open in your editor") : "⌘-click to open"}
      </span>
    </div>
  );
}
