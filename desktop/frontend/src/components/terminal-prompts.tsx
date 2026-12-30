import { useState } from "react";
import { toast } from "sonner";
import { AddIcon, DeleteIcon, EditIcon, PromptsIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage, TerminalService, type Snippet } from "@/lib/api";
import { fillPrompt } from "@/lib/terminal-text";
import { liveTerminal, setTerminalOptions, useTerminals, type TerminalTab } from "@/lib/terminals";

/** Saved prompts, put in the agent's prompt with one click. */
export function PromptsMenu({ tab }: { tab: TerminalTab }) {
  const { options } = useTerminals();
  const [editing, setEditing] = useState(false);
  const list = options?.snippets ?? [];

  async function use(s: Snippet) {
    try {
      const live = liveTerminal(tab.key);
      await live?.insert(fillPrompt(s.text, await TerminalService.Place(tab.dir)));
      live?.term.focus();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="ghost" size="icon-sm" aria-label="Saved prompts" title="Saved prompts">
            <PromptsIcon />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-64" onCloseAutoFocus={(e) => e.preventDefault()}>
          {list.map((s, i) => (
            <DropdownMenuItem key={i} onSelect={() => void use(s)} title={s.text}>
              <span className="grid min-w-0">
                <span className="truncate">{s.name}</span>
                <span className="text-muted-foreground truncate text-xs">{s.text}</span>
              </span>
            </DropdownMenuItem>
          ))}
          {list.length > 0 && <DropdownMenuSeparator />}
          <DropdownMenuItem onSelect={() => setEditing(true)}>
            <EditIcon />
            Edit prompts…
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {editing && <PromptsDialog list={list} onClose={() => setEditing(false)} />}
    </>
  );
}

function PromptsDialog({ list, onClose }: { list: Snippet[]; onClose: () => void }) {
  const [draft, setDraft] = useState(() => list.map((s, i) => ({ ...s, id: i })));
  const [next, setNext] = useState(list.length);
  const change = (id: number, c: Partial<Snippet>) => setDraft((d) => d.map((s) => (s.id === id ? { ...s, ...c } : s)));

  async function save(snippets: Snippet[] | null) {
    try {
      setTerminalOptions(await TerminalService.SetSnippets(snippets));
      onClose();
    } catch (err) {
      toast.error(errorMessage(err));
    }
  }

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Saved prompts</DialogTitle>
          <DialogDescription>
            A prompt is put in the agent&apos;s terminal, and you press Enter to send it. <code>{"{project}"}</code>, <code>{"{branch}"}</code> and{" "}
            <code>{"{ticket}"}</code> are filled in from where the terminal is.
          </DialogDescription>
        </DialogHeader>
        <ul className="grid max-h-[50vh] gap-3 overflow-y-auto p-1">
          {draft.map((s) => (
            <li key={s.id} className="grid gap-2 rounded-lg border p-3">
              <div className="flex gap-2">
                <Input aria-label="Name" placeholder="Name" value={s.name} onChange={(e) => change(s.id, { name: e.target.value })} />
                <Button variant="ghost" size="icon" onClick={() => setDraft((d) => d.filter((x) => x.id !== s.id))} aria-label={`Delete ${s.name || "this prompt"}`}>
                  <DeleteIcon />
                </Button>
              </div>
              <Textarea aria-label={`Prompt for ${s.name || "the new one"}`} placeholder="Prompt" rows={2} value={s.text} onChange={(e) => change(s.id, { text: e.target.value })} />
            </li>
          ))}
        </ul>
        <Button
          variant="outline"
          size="sm"
          className="justify-self-start"
          onClick={() => {
            setDraft((d) => [...d, { id: next, name: "", text: "" }]);
            setNext(next + 1);
          }}
        >
          <AddIcon />
          Add a prompt
        </Button>
        <DialogFooter>
          <Button variant="ghost" className="sm:mr-auto" onClick={() => void save(null)}>
            Use the original prompts
          </Button>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => void save(draft.map(({ name, text }) => ({ name, text })))}>Save</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
