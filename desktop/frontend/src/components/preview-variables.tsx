import { useId, useState } from "react";
import { InfoIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { looksSecret, type EnvOptions, type SavedEnv } from "@/lib/preview-env";

function VariableField({ name, value, options, sample, onChange }: { name: string; value: string; options: string[]; sample?: string; onChange: (v: string) => void }) {
  const id = useId();
  const secret = looksSecret(name, value);
  return (
    <div className="grid gap-1 text-xs">
      <label htmlFor={id} className="flex items-baseline justify-between gap-2">
        <code className="min-w-0 [overflow-wrap:anywhere]">{name}</code>
        {secret && <span id={`${id}-note`} className="text-muted-foreground shrink-0">Forgotten when you close the preview</span>}
      </label>
      <input
        id={id}
        data-slot="input"
        type={secret ? "password" : "text"}
        aria-describedby={secret ? `${id}-note` : undefined}
        list={options.length && !secret ? `${id}-options` : undefined}
        value={value}
        placeholder={sample !== undefined ? `Sample value${sample ? `: ${sample}` : " (empty)"}` : options.length ? `For example ${options[0]}` : undefined}
        autoComplete="off"
        autoCapitalize="none"
        autoCorrect="off"
        spellCheck={false}
        onChange={(e) => onChange(e.target.value)}
        className="bg-background h-8 rounded-md border px-2 font-mono"
      />
      {options.length > 0 && !secret && (
        <datalist id={`${id}-options`}>
          {options.map((o) => (
            <option key={o} value={o} />
          ))}
        </datalist>
      )}
    </div>
  );
}

export function PreviewVariables({ wanted, others, undecided, saved, secrets, options, onClose, onApply }: {
  wanted: string[];
  others: string[];
  undecided: string[];
  saved: SavedEnv;
  secrets: Record<string, string>;
  options: EnvOptions;
  onClose: () => void;
  onApply: (typed: Record<string, string>, shown: string[], samples: boolean) => void;
}) {
  const [typed, setTyped] = useState<Record<string, string>>(() => ({ ...saved.values, ...secrets }));
  const field = (name: string) => (
    <VariableField
      key={name}
      name={name}
      value={typed[name] ?? ""}
      options={options[name]?.values ?? []}
      sample={saved.samples[name]}
      onChange={(v) => setTyped((prev) => ({ ...prev, [name]: v }))}
    />
  );
  // The app's other variables only count once they have a value.
  const shown = [...new Set([...wanted, ...undecided, ...others.filter((n) => typed[n])])];
  const empty = [...wanted, ...undecided].some((n) => !typed[n] && !(n in saved.samples));
  return (
    <Dialog open onOpenChange={(open) => { if (!open) onClose(); }}>
      <DialogContent className="max-h-[80vh] overflow-y-auto sm:max-w-lg">
        <DialogTitle>Environment variables</DialogTitle>
        <DialogDescription>
          {wanted.length ? "The component reads these when it draws." : "The app's config reads these when it starts."} Type values, or use sample values.
        </DialogDescription>
        <form className="grid gap-4" onSubmit={(e) => {
          e.preventDefault();
          onApply(typed, shown, false);
        }}>
          {wanted.length > 0 && <div className="grid gap-3">{wanted.map(field)}</div>}
          {others.length > 0 && (
            <details open={!wanted.length || others.some((n) => undecided.includes(n))}>
              <summary className="cursor-pointer text-sm font-medium">{wanted.length ? "Other variables in the app" : "Variables in the app"} ({others.length})</summary>
              <div className="mt-2 grid gap-3">{others.map(field)}</div>
            </details>
          )}
          <p className="text-muted-foreground flex gap-1.5 text-xs">
            <InfoIcon className="mt-0.5 size-3.5 shrink-0" />
            <span>Dogumentor doesn&apos;t read your .env files. What you type stays on this computer and isn&apos;t shown to agents.</span>
          </p>
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>Cancel</Button>
            {empty && (
              <Button type="button" variant="outline" onClick={() => onApply(typed, shown, true)}>Use sample values</Button>
            )}
            <Button type="submit">Render preview</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
