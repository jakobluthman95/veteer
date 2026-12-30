import { useEffect, useState } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage, TerminalService, type LinkedDoc } from "@/lib/api";

/** Keeps selected output in a new doc, or in one about the same ticket. */
export function SaveOutputDialog({ dir, output, onClose, onOpenDoc }: { dir: string; output: string; onClose: () => void; onOpenDoc: (rel: string) => void }) {
  const [title, setTitle] = useState("");
  const [ticket, setTicket] = useState("");
  const [note, setNote] = useState("");
  const [text, setText] = useState(output);
  const [docs, setDocs] = useState<LinkedDoc[]>([]);
  const [doc, setDoc] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    TerminalService.Place(dir)
      .then((p) => setTicket((t) => t || p.ticket))
      .catch(() => null);
  }, [dir]);

  useEffect(() => {
    let live = true;
    const t = setTimeout(() => {
      TerminalService.TicketDocs(ticket)
        .then((found) => {
          if (!live) return;
          const own = (found ?? []).filter((d) => d.own);
          setDocs(own);
          setDoc((d) => (own.some((o) => o.rel === d) ? d : ""));
        })
        .catch(() => live && setDocs([]));
    }, 250);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [ticket]);

  async function save() {
    setBusy(true);
    try {
      const rel = await TerminalService.SaveOutput({ dir, title, ticket, note, output: text, doc });
      toast.success(doc ? "Added to the doc" : "Saved as a doc", { description: rel, action: { label: "Open", onClick: () => onOpenDoc(rel) } });
      onClose();
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            void save();
          }}
        >
          <DialogHeader>
            <DialogTitle>Save output as a doc</DialogTitle>
            <DialogDescription>Check that it has no passwords or keys in it: docs can be shared and published.</DialogDescription>
          </DialogHeader>
          <div className="grid grid-cols-[1fr_9rem] gap-3">
            <div className="grid gap-2">
              <Label htmlFor="save-title">Title</Label>
              <Input id="save-title" autoFocus required value={title} onChange={(e) => setTitle(e.target.value)} />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="save-ticket">Ticket (optional)</Label>
              <Input id="save-ticket" value={ticket} onChange={(e) => setTicket(e.target.value)} placeholder="ABC-123" />
            </div>
          </div>
          {docs.length > 0 && (
            <div className="grid gap-2">
              <Label htmlFor="save-doc">Where</Label>
              <select id="save-doc" data-slot="native-select" value={doc} onChange={(e) => setDoc(e.target.value)} className="bg-background h-9 w-full rounded-md border px-2 text-sm">
                <option value="">A new doc</option>
                {docs.map((d) => (
                  <option key={d.rel} value={d.rel}>
                    At the end of: {d.title}
                  </option>
                ))}
              </select>
            </div>
          )}
          <div className="grid gap-2">
            <Label htmlFor="save-note">Note (optional)</Label>
            <Textarea id="save-note" rows={2} value={note} onChange={(e) => setNote(e.target.value)} />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="save-output">Output</Label>
            <Textarea id="save-output" rows={8} value={text} onChange={(e) => setText(e.target.value)} className="max-h-64 font-mono text-xs" />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !title.trim() || !text.trim()}>
              Save
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
