import { useEffect, useState } from "react";
import { toast } from "sonner";
import { LoadingIcon, SendIcon } from "@/components/icons";
import { TargetName, TargetOptions } from "@/components/target-options";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { BrowserService, errorMessage, TerminalService, type RepoStatus } from "@/lib/api";
import { pageAgent, pageComments, pageRoots, siteOf, type PageComment } from "@/lib/browser";
import { useTargets } from "@/lib/use-targets";

const anyAgent = "any";
const start = "start:";

export function PageSendDialog({
  comments,
  repos,
  onAddRepo,
  onClose,
  onOpenTerminal,
  onPeek,
}: {
  comments: PageComment[];
  repos: RepoStatus[];
  onAddRepo: () => void;
  onClose: () => void;
  onOpenTerminal: (id: string) => void;
  onPeek: (id: string) => void;
}) {
  const site = siteOf(comments[0]?.url ?? "");
  const [root, setRoot] = useState(() => {
    const last = pageRoots.get()[site];
    return repos.some((r) => r.path === last) ? last : repos.length === 1 ? repos[0].path : "";
  });
  const [agents, setAgents] = useState<{ id: string; label: string }[] | null>(null);
  const [picked, setPicked] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const targets = useTargets(root);

  useEffect(() => {
    void TerminalService.Options()
      .then((o) => setAgents(o.agents ?? []))
      .catch((err) => {
        setAgents([]);
        toast.error(errorMessage(err));
      });
    void BrowserService.ProjectOf(comments.flatMap((c) => c.elements.map((e) => e.file).filter(Boolean)))
      .then((found) => found && setRoot(found))
      .catch(() => null);
    // Only when it opens: the comments don't change while it's open.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const known = (id: string) => id === anyAgent || targets.some((t) => t.id && t.id === id) || !!agents?.some((a) => start + a.id === id);
  const inProject = targets.find((t) => root && t.terminal && (t.dir === root || t.dir.startsWith(`${root}/`)));
  const target = [picked, inProject?.id ?? "", pageAgent.get(), agents?.length ? start + agents[0].id : ""].find((id) => id && known(id)) ?? anyAgent;
  const startsNew = target.startsWith(start);
  const chosen = targets.find((t) => (t.id || anyAgent) === target);
  const newAgent = agents?.find((a) => start + a.id === target);

  async function send() {
    setBusy(true);
    try {
      const sent = await BrowserService.Send({
        comments: comments.map((c) => ({ text: c.text, picture: c.picture, place: { url: c.url, ...c.view, area: c.area, box: c.box, elements: c.elements } })),
        note,
        target: target === anyAgent ? "" : target,
        root: startsNew ? root : "",
      });
      const to = newAgent?.label ?? chosen?.label ?? "any agent";
      const ids = new Set(comments.map((c) => c.id));
      pageComments.set(pageComments.get().map((c) => (ids.has(c.id) ? { ...c, sentTo: to } : c)));
      pageAgent.set(target);
      if (startsNew && site) pageRoots.set({ ...pageRoots.get(), [site]: root });
      onClose();
      const terminal = sent?.terminal;
      toast.success(sent?.note || `Sent to ${to}. It arrives ${chosen?.delivery ?? "when an agent next checks for reviews"}.`, {
        position: terminal ? "top-center" : undefined,
        action: terminal ? { label: "Open in Terminal", onClick: () => onOpenTerminal(terminal) } : undefined,
      });
      if (terminal) onPeek(terminal);
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{comments.length === 1 ? "Send the comment to an agent" : `Send ${comments.length} comments to an agent`}</DialogTitle>
          <DialogDescription>The agent gets each comment with its picture, its address, and what's known about the element.</DialogDescription>
        </DialogHeader>
        <div className="grid grid-cols-[minmax(0,1fr)] gap-4">
          <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
            <Label htmlFor="page-agent">Agent</Label>
            <Select value={target} onValueChange={setPicked}>
              <SelectTrigger id="page-agent" className="w-full">
                <SelectValue>{newAgent ? `New ${newAgent.label}` : chosen ? <TargetName target={chosen} /> : "Any agent"}</SelectValue>
              </SelectTrigger>
              <SelectContent>
                {!!agents?.length && (
                  <SelectGroup>
                    <SelectLabel>Start a new one in the terminal</SelectLabel>
                    {agents.map((a) => (
                      <SelectItem key={a.id} value={start + a.id}>
                        {a.label}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                )}
                <TargetOptions targets={targets} anyValue={anyAgent} />
              </SelectContent>
            </Select>
            {!startsNew && chosen && <p className="text-muted-foreground text-xs">Arrives {chosen.delivery}.</p>}
          </div>
          {startsNew && (
            <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
              <Label htmlFor="page-project">Project</Label>
              {repos.length === 0 ? (
                <Button variant="outline" className="justify-self-start" onClick={onAddRepo}>
                  Add a project
                </Button>
              ) : (
                <Select value={root} onValueChange={setRoot}>
                  <SelectTrigger id="page-project" className="w-full">
                    <SelectValue placeholder="Pick the page's project" />
                  </SelectTrigger>
                  <SelectContent>
                    {repos.map((r) => (
                      <SelectItem key={r.path} value={r.path}>
                        {r.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
              <p className="text-muted-foreground text-xs">It works in the project as it is now, on the current branch.</p>
            </div>
          )}
          <div className="grid gap-1.5">
            <Label htmlFor="page-note">
              Anything to add? <span className="text-muted-foreground font-normal">(optional)</span>
            </Label>
            <Textarea id="page-note" rows={2} value={note} placeholder="What goes for all the comments" onChange={(e) => setNote(e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            Cancel
          </Button>
          <Button onClick={() => void send()} disabled={busy || !agents || (startsNew && !root)}>
            {busy ? <LoadingIcon className="animate-spin" /> : <SendIcon />}
            Send
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
