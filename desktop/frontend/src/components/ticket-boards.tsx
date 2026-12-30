import { useEffect, useState } from "react";
import { toast } from "sonner";
import { AttentionIcon, CheckIcon, LoadingIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { errorMessage, TicketService, type FollowedBoard, type JiraBoard } from "@/lib/api";
import { createStore } from "@/lib/store";
import { ticketView } from "@/lib/tickets";

export const pickingBoards = createStore(false);

export function BoardDialog({ followed }: { followed: FollowedBoard[] }) {
  const [name, setName] = useState("");
  const [boards, setBoards] = useState<JiraBoard[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(0);
  useEffect(() => {
    let live = true;
    const timer = setTimeout(
      () => {
        setError("");
        TicketService.FindBoards(name)
          .then((b) => live && setBoards(b ?? []))
          .catch((err) => live && (setBoards([]), setError(errorMessage(err))));
      },
      name ? 300 : 0,
    );
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [name]);
  const change = async (b: JiraBoard, follow: boolean) => {
    setBusy(b.id);
    try {
      if (follow) {
        await TicketService.FollowBoard(b);
        ticketView.set(`board:${b.id}`);
      } else await TicketService.UnfollowBoard(b.id);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(0);
    }
  };
  return (
    <Dialog open onOpenChange={(o) => !o && pickingBoards.set(false)}>
      <DialogContent className="flex max-h-[80vh] flex-col">
        <DialogHeader>
          <DialogTitle>Boards</DialogTitle>
          <DialogDescription>Follow a board to see its sprint and backlog on the Tickets page.</DialogDescription>
        </DialogHeader>
        <Input autoFocus aria-label="Search boards" placeholder="Search by name or project key" value={name} onChange={(e) => setName(e.target.value)} />
        {error && (
          <p role="alert" className="flex items-start gap-2 text-sm">
            <AttentionIcon className="text-warning mt-0.5 size-4 shrink-0" />
            {error}
          </p>
        )}
        {!boards ? (
          <p role="status" className="text-muted-foreground flex items-center gap-2 text-sm">
            <LoadingIcon className="animate-spin" />
            Reading the boards…
          </p>
        ) : (
          <ul aria-label="Boards" className="-mx-2 min-h-0 flex-1 overflow-y-auto">
            {boards.map((b) => {
              const on = followed.some((f) => f.id === b.id);
              return (
                <li key={b.id} className="flex items-center gap-3 px-2 py-1.5">
                  <span className="grid min-w-0 flex-1 text-sm">
                    <span className="truncate font-medium">{b.name}</span>
                    <span className="text-muted-foreground truncate text-xs">{[b.place, b.project].filter(Boolean).join(" · ")}</span>
                  </span>
                  <Button size="sm" variant={on ? "ghost" : "outline"} disabled={busy !== 0} aria-label={`${on ? "Stop following" : "Follow"} ${b.name}`} onClick={() => void change(b, !on)}>
                    {busy === b.id ? <LoadingIcon className="animate-spin" /> : on && <CheckIcon />}
                    {on ? "Following" : "Follow"}
                  </Button>
                </li>
              );
            })}
            {boards.length === 0 && !error && <li className="text-muted-foreground px-2 text-sm">No boards match.</li>}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  );
}
