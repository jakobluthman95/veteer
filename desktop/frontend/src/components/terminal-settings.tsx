import { useEffect, useState } from "react";
import { useTheme } from "next-themes";
import { toast } from "sonner";
import { Choice, Choices } from "@/components/appearance-choices";
import { LoadingIcon, RefreshIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { errorMessage, TerminalService, type TerminalLook, type TerminalOptions } from "@/lib/api";
import { appColors } from "@/lib/terminal-look";
import { setTerminalOptions, useTerminals } from "@/lib/terminals";

const sizes = [10, 11, 12, 13, 14, 15, 16, 18, 20, 24];

export function TerminalSettings() {
  const { options } = useTerminals();
  const { resolvedTheme } = useTheme();
  const [looks, setLooks] = useState<TerminalLook[]>([]);
  const mode = resolvedTheme === "light" ? "light" : "dark";

  const change = async (next: Promise<TerminalOptions>) => {
    try {
      setTerminalOptions(await next);
      return true;
    } catch (err) {
      toast.error(errorMessage(err));
      return false;
    }
  };
  useEffect(() => {
    void change(TerminalService.Options());
    TerminalService.Looks().then((l) => setLooks(l ?? []));
  }, []);
  if (!options) return <LoadingIcon className="text-muted-foreground animate-spin" />;

  const look = options.look;
  const css = getComputedStyle(document.documentElement);
  const own = appColors((name) => css.getPropertyValue("--" + name).trim());
  const shown = look && !looks.some((l) => l.id === look.id) ? [look, ...looks] : looks;
  const shellName = (path: string) => path.split("/").pop();

  return (
    <section className="grid grid-cols-[minmax(0,1fr)] gap-6 text-sm">
      <div className="grid gap-1">
        <h2 className="text-base font-semibold">Terminal</h2>
        <p className="text-muted-foreground">
          Terminals here run your own shell. Their look can be copied from a profile in iTerm or Terminal.
        </p>
      </div>
      <Choices
        label="Look"
        value={look?.id ?? "app"}
        onChange={(id) => void change(TerminalService.UseLook(id === "app" ? "" : id))}
        className="grid-cols-2 sm:grid-cols-3"
      >
        <Choice value="app" name="Dogumentor" about="Follows your theme">
          <Swatch colors={own} font="var(--app-font-mono)" />
        </Choice>
        {shown.map((l) => (
          <Choice key={l.id} value={l.id} name={l.profile} about={l.isDefault ? `${l.app}, your default` : l.app}>
            <Swatch colors={l[mode]} font={`"${l.font}", Menlo, monospace`} />
          </Choice>
        ))}
      </Choices>
      {look && (
        <div className="grid justify-items-start gap-2">
          <p className="text-muted-foreground text-xs">
            Copied from {look.app}: colors, font, cursor and spacing. Later changes in {look.app} don't show up here until you
            copy it again.
            {(look.skipped ?? []).length > 0 && <> Not copied: {look.skipped!.join(", ")}.</>}
          </p>
          <Button
            variant="outline"
            size="sm"
            onClick={async () => {
              if (await change(TerminalService.UseLook(look.id))) toast.success(`Copied from ${look.app}`);
            }}
          >
            <RefreshIcon />
            Copy again
          </Button>
        </div>
      )}
      <div className="grid grid-cols-2 gap-4">
        <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
          <Label htmlFor="terminal-size">Font size</Label>
          <select
            id="terminal-size"
            data-slot="native-select"
            value={options.fontSize}
            onChange={(e) => void change(TerminalService.SetFontSize(Number(e.target.value)))}
            className="bg-background h-8 w-full rounded-md border px-2 text-xs"
          >
            <option value={0}>{look ? `From ${look.app} (${look.fontSize})` : "Default (13)"}</option>
            {sizes.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </select>
        </div>
        <div className="grid grid-cols-[minmax(0,1fr)] gap-2">
          <Label htmlFor="terminal-shell">Shell for new terminals</Label>
          <select
            id="terminal-shell"
            data-slot="native-select"
            value={options.shell}
            onChange={(e) => void change(TerminalService.SetShell(e.target.value))}
            className="bg-background h-8 w-full rounded-md border px-2 text-xs"
          >
            <option value="">Your login shell ({shellName(options.shells?.[0] ?? "")})</option>
            {options.shells?.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
        </div>
      </div>
      <div className="flex items-start gap-2">
        <Checkbox
          id="terminal-notify"
          checked={!options.quiet}
          onCheckedChange={(on) => void change(TerminalService.SetQuiet(on !== true))}
          className="mt-0.5"
        />
        <div className="grid gap-1">
          <Label htmlFor="terminal-notify">Notify me when an agent is done or waiting for me</Label>
          <p className="text-muted-foreground text-xs">Only while Dogumentor isn&apos;t in front.</p>
        </div>
      </div>
      <div className="flex items-start gap-2">
        <Checkbox
          id="terminal-glow"
          checked={!options.still}
          onCheckedChange={(on) => void change(TerminalService.SetStill(on !== true))}
          className="mt-0.5"
        />
        <div className="grid gap-1">
          <Label htmlFor="terminal-glow">Glow around the terminal while an agent works</Label>
          <p className="text-muted-foreground text-xs">It pulses slowly while the agent works, turns yellow when it needs you, and green when it&apos;s done.</p>
        </div>
      </div>
    </section>
  );
}

function Swatch({ colors, font }: { colors: { background: string; foreground: string; ansi: string[] | null }; font: string }) {
  const ansi = colors.ansi ?? [];
  return (
    <span
      aria-hidden="true"
      className="mb-2 flex h-10 items-center gap-1.5 overflow-hidden rounded-md border px-2 text-xs"
      style={{ background: colors.background, color: colors.foreground, fontFamily: font }}
    >
      <span style={{ color: ansi[2] }}>~</span>
      <span>ls</span>
      <span className="ml-auto flex gap-1">
        {[1, 2, 3, 4, 5, 6].map((i) => (
          <span key={i} className="size-2 rounded-full" style={{ background: ansi[i] }} />
        ))}
      </span>
    </span>
  );
}
