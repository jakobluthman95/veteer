import { useCallback, useEffect, useId, useState } from "react";
import { toast } from "sonner";
import { CrossIcon, ErrorIcon, LoadingIcon, ServerIcon, StartIcon, StopIcon, TerminalIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { BrowserService, errorMessage, type PageServer, type RepoStatus, type ServerCommand, type ServerFolder } from "@/lib/api";
import { lastServers, serverName, shortAddress, startServer, startingServer, suggestCommand } from "@/lib/dev-servers";

type Props = { repos: RepoStatus[]; onAddRepo: () => void; onOpen: (address: string) => void; onTerminal: (id: string) => void };

const own = "own";
const scriptKey = (c: ServerCommand) => `${c.folder}\n${c.script}`;

export function ServersButton(props: Props) {
  const [open, setOpen] = useState(false);
  const starting = startingServer.use();
  const then = (fn: (v: string) => void) => (v: string) => {
    setOpen(false);
    fn(v);
  };
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type="button" size="sm" variant="outline">
          {starting && !starting.error ? <LoadingIcon className="animate-spin motion-reduce:animate-none" /> : <ServerIcon />}
          Servers
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-96" aria-label="Servers">
        <DevServers {...props} onOpen={then(props.onOpen)} onTerminal={then(props.onTerminal)} />
      </PopoverContent>
    </Popover>
  );
}

export function DevServers({ repos, onAddRepo, onOpen, onTerminal }: Props) {
  const [servers, setServers] = useState<PageServer[] | null>(null);
  const starting = startingServer.use();
  const look = useCallback(
    () =>
      BrowserService.Servers()
        .then((list) => setServers(list ?? []))
        .catch(() => setServers((now) => now ?? [])),
    [],
  );
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    let gone = false;
    const again = () => {
      timer = setTimeout(() => void (document.hidden ? Promise.resolve() : look()).finally(() => !gone && again()), 4000);
    };
    void look().finally(() => !gone && again());
    return () => {
      gone = true;
      clearTimeout(timer);
    };
  }, [look, starting]);
  const stop = async (terminal: string) => {
    try {
      await BrowserService.StopServer(terminal);
      if (startingServer.get()?.terminal === terminal) startingServer.set(null);
      setServers((now) => now?.filter((s) => s.terminal !== terminal) ?? null);
    } catch (err) {
      toast.error(errorMessage(err));
    }
  };
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-5 text-sm">
      <section className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
        <h2 className="font-semibold">Running now</h2>
        {!servers && <p className="text-muted-foreground">Looking for servers…</p>}
        {servers?.length === 0 && !starting && <p className="text-muted-foreground">No servers are running.</p>}
        {!!servers?.length && (
          <ul className="-mx-2 grid grid-cols-[minmax(0,1fr)]">
            {servers.map((s) => (
              <li key={s.address} className="hover:bg-accent flex items-center gap-1 rounded-md pr-1">
                <button type="button" className="grid min-w-0 flex-1 rounded-md px-2 py-1.5 text-left" onClick={() => onOpen(s.address)}>
                  <span className="truncate font-medium">{serverName(s)}</span>
                  <span className="text-muted-foreground truncate text-xs">{shortAddress(s.address)}</span>
                </button>
                {s.terminal && <TerminalButton name={serverName(s)} onClick={() => onTerminal(s.terminal)} />}
                {s.started && <StopButton name={serverName(s)} onClick={() => void stop(s.terminal)} />}
              </li>
            ))}
          </ul>
        )}
        {starting && (
          <div role="status" className="flex items-start gap-2">
            {starting.error ? <ErrorIcon className="text-destructive mt-0.5 size-4 shrink-0" /> : <LoadingIcon className="mt-0.5 size-4 shrink-0 animate-spin motion-reduce:animate-none" />}
            <span className="min-w-0 flex-1 break-words">
              {starting.error ? `${starting.name} didn't start: ${starting.error}` : `Starting ${starting.name}. Its page opens when it's ready.`}
            </span>
            <TerminalButton name={starting.name} onClick={() => onTerminal(starting.terminal)} />
            {starting.error ? (
              <Button type="button" size="icon-sm" variant="ghost" aria-label="Close" title="Close this and its terminal" onClick={() => void stop(starting.terminal)}>
                <CrossIcon />
              </Button>
            ) : (
              <StopButton name={starting.name} onClick={() => void stop(starting.terminal)} />
            )}
          </div>
        )}
      </section>
      <section className="grid grid-cols-[minmax(0,1fr)] gap-3">
        <h2 className="font-semibold">Start a dev server</h2>
        {repos.length === 0 ? (
          <Button type="button" size="sm" variant="outline" className="justify-self-start" onClick={onAddRepo}>
            Add a project
          </Button>
        ) : (
          <StartForm repos={repos} busy={!!starting && !starting.error} />
        )}
      </section>
    </div>
  );
}

function TerminalButton({ name, onClick }: { name: string; onClick: () => void }) {
  return (
    <Button type="button" size="icon-sm" variant="ghost" aria-label={`Show the terminal of ${name}`} title="Show terminal" onClick={onClick}>
      <TerminalIcon />
    </Button>
  );
}

function StopButton({ name, onClick }: { name: string; onClick: () => void }) {
  return (
    <Button type="button" size="icon-sm" variant="ghost" aria-label={`Stop ${name}`} title="Stop the server and close its terminal" onClick={onClick}>
      <StopIcon />
    </Button>
  );
}

function StartForm({ repos, busy }: { repos: RepoStatus[]; busy: boolean }) {
  const id = useId();
  const last = lastServers.use();
  const [root, setRoot] = useState(() => (repos.some((r) => r.path === last.project) ? last.project : repos[0].path));
  const [folders, setFolders] = useState<ServerFolder[]>([]);
  const [dir, setDir] = useState("");
  const [found, setFound] = useState<ServerCommand[] | null>(null);
  const [folder, setFolder] = useState("");
  const [command, setCommand] = useState("");
  const [sending, setSending] = useState(false);
  const name = repos.find((r) => r.path === root)?.name ?? "";

  useEffect(() => {
    let old = false;
    setFound(null);
    setFolders([]);
    setDir("");
    void (async () => {
      const before = lastServers.get().chosen[root];
      const copies = (await BrowserService.ServerFolders(root)) ?? [];
      const at = copies.some((f) => f.dir === before?.dir) ? before.dir : root;
      const scripts = (await BrowserService.ServerCommands(at)) ?? [];
      if (old) return;
      const first = suggestCommand(scripts, before);
      setFolders(copies);
      setDir(at);
      setFound(scripts);
      setFolder(first.folder);
      setCommand(first.command);
    })().catch((err) => {
      if (old) return;
      setFound([]);
      toast.error(errorMessage(err));
    });
    return () => {
      old = true;
    };
  }, [root]);

  const script = found?.find((c) => c.folder === folder && c.run === command);
  const start = async () => {
    setSending(true);
    try {
      await startServer(root, name, { dir, folder, command: command.trim() });
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setSending(false);
    }
  };
  return (
    <form
      className="grid grid-cols-[minmax(0,1fr)] gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        e.stopPropagation();
        void start();
      }}
    >
      <Field id={`${id}-project`} label="Project">
        <Select value={root} onValueChange={setRoot}>
          <SelectTrigger id={`${id}-project`} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {repos.map((r) => (
              <SelectItem key={r.path} value={r.path}>
                {r.name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      {folders.length > 1 && (
        <Field id={`${id}-copy`} label="Branch">
          <Select value={dir} onValueChange={setDir}>
            <SelectTrigger id={`${id}-copy`} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {folders.map((f) => (
                <SelectItem key={f.dir} value={f.dir}>
                  {f.branch || f.dir.split("/").at(-1)}
                  {f.dir !== root && <span className="text-muted-foreground"> · worktree</span>}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      )}
      {!!found?.length && (
        <Field id={`${id}-script`} label="Script">
          <Select
            value={script ? scriptKey(script) : own}
            onValueChange={(v) => {
              const c = found.find((c) => scriptKey(c) === v);
              setFolder(c?.folder ?? "");
              setCommand(c?.run ?? "");
            }}
          >
            <SelectTrigger id={`${id}-script`} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {found.map((c) => (
                <SelectItem key={scriptKey(c)} value={scriptKey(c)}>
                  {c.script}
                  {c.folder && <span className="text-muted-foreground"> · {c.folder}</span>}
                </SelectItem>
              ))}
              <SelectItem value={own}>Another command</SelectItem>
            </SelectContent>
          </Select>
        </Field>
      )}
      <Field id={`${id}-command`} label="Command">
        <Input
          id={`${id}-command`}
          className="font-mono text-xs md:text-xs"
          value={command}
          spellCheck={false}
          disabled={!found}
          placeholder={found ? "Such as npm run dev" : "Looking for scripts…"}
          onChange={(e) => setCommand(e.target.value)}
        />
        <p className="text-muted-foreground text-xs">Runs in a new terminal in {folder ? <span className="font-mono">{folder}</span> : "the project's folder"}.</p>
      </Field>
      <Button type="submit" size="sm" className="justify-self-start" disabled={!dir || !command.trim() || sending || busy}>
        <StartIcon />
        Start
      </Button>
    </form>
  );
}

function Field({ id, label, children }: { id: string; label: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {children}
    </div>
  );
}
