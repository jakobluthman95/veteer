import type { CSSProperties, ReactNode } from "react";
import { useTheme } from "next-themes";
import { RadioGroup as RadioGroupPrimitive } from "radix-ui";
import { CheckIcon, DarkIcon, LightIcon, SystemIcon } from "@/components/icons";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { defaultAppearance, designs, fonts, themes, type Palette } from "@/lib/appearance";
import { setAppearance, useAppearance } from "@/lib/use-appearance";
import { cn } from "@/lib/utils";

const modes = [
  { id: "system", name: "Match the system", icon: SystemIcon },
  { id: "light", name: "Light", icon: LightIcon },
  { id: "dark", name: "Dark", icon: DarkIcon },
];

export function AppearanceChoices() {
  const { theme: mode = "system", resolvedTheme, setTheme } = useTheme();
  const chosen = useAppearance();
  const isDefault = (Object.keys(defaultAppearance) as (keyof typeof defaultAppearance)[]).every(
    (k) => chosen[k] === defaultAppearance[k],
  );

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6 text-sm">
      <Sample />
      <Choices label="Light or dark" value={mode} onChange={setTheme} className="grid-cols-3">
        {modes.map((m) => (
          <Choice key={m.id} value={m.id} name={m.name} className="flex-row items-center gap-2 [&>span]:flex-1">
            <m.icon className="text-muted-foreground size-4 shrink-0" />
          </Choice>
        ))}
      </Choices>
      <Choices label="Theme" value={chosen.theme} onChange={(theme) => setAppearance({ theme })} className="grid-cols-2 sm:grid-cols-3">
        {themes.map((t) => (
          <Choice key={t.id} value={t.id} name={t.name} about={t.about}>
            <Colors palette={resolvedTheme === "light" ? t.light : t.dark} />
          </Choice>
        ))}
      </Choices>
      <Choices label="Design" value={chosen.design} onChange={(design) => setAppearance({ design })} className="grid-cols-2 sm:grid-cols-3">
        {designs.map((d) => (
          <Choice key={d.id} value={d.id} name={d.name} about={d.about}>
            <Shapes design={d.id} />
          </Choice>
        ))}
      </Choices>
      <Choices label="Font" value={chosen.font} onChange={(font) => setAppearance({ font })} className="grid-cols-2 sm:grid-cols-3">
        {fonts.map((f) => (
          <Choice key={f.id} value={f.id} name={f.name} about={f.about}>
            <span className="mb-1.5 flex items-baseline gap-2" aria-hidden="true">
              <span className="text-2xl font-medium" style={{ fontFamily: f.heading }}>
                Ag
              </span>
              <span style={{ fontFamily: f.sans }}>Read on</span>
              <span className="text-xs" style={{ fontFamily: f.mono }}>
                x = 10
              </span>
            </span>
          </Choice>
        ))}
      </Choices>
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="outline" size="sm" disabled={isDefault} onClick={() => setAppearance(defaultAppearance)}>
          Use the original look
        </Button>
        <span className="text-muted-foreground text-xs">Whiteboards only follow light and dark.</span>
      </div>
    </div>
  );
}

function Sample() {
  return (
    <div data-slot="card" className="grid gap-3 rounded-lg border p-4" inert>
      <div className="flex items-center justify-between gap-3">
        <span className="font-heading text-lg font-medium">Faster search</span>
        <Badge variant="outline" className="border-success/40 bg-success/10 text-success">
          Passed
        </Badge>
      </div>
      <p className="text-muted-foreground">
        Results load while you type. See <span className="text-link underline underline-offset-2">the search plan</span>.
      </p>
      <Input aria-label="Example field" placeholder="Add a comment" className="max-w-xs" />
      <div className="flex flex-wrap gap-2">
        <Button size="sm">Apply change</Button>
        <Button size="sm" variant="outline">
          Resolve
        </Button>
      </div>
    </div>
  );
}

export function Choices({
  label,
  value,
  onChange,
  className,
  children,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  className?: string;
  children: ReactNode;
}) {
  return (
    <section className="grid gap-2">
      <h3 className="font-medium">{label}</h3>
      <RadioGroupPrimitive.Root aria-label={label} value={value} onValueChange={onChange} className={cn("grid gap-2", className)}>
        {children}
      </RadioGroupPrimitive.Root>
    </section>
  );
}

export function Choice({
  value,
  name,
  about,
  className,
  children,
}: {
  value: string;
  name: string;
  about?: string;
  className?: string;
  children?: ReactNode;
}) {
  return (
    <RadioGroupPrimitive.Item
      value={value}
      className={cn(
        "border-input hover:border-muted-foreground data-[state=checked]:border-ring data-[state=checked]:ring-ring focus-visible:outline-ring flex min-w-0 flex-col rounded-lg border p-2.5 text-left outline-offset-2 focus-visible:outline-2 data-[state=checked]:ring-1",
        className,
      )}
    >
      {children}
      <span className="flex min-h-5 min-w-0 items-center justify-between gap-2 font-medium">
        {name}
        <RadioGroupPrimitive.Indicator className="bg-primary text-primary-foreground grid size-4 shrink-0 place-items-center rounded-full">
          <CheckIcon className="size-3" />
        </RadioGroupPrimitive.Indicator>
      </span>
      {about && <span className="text-muted-foreground text-xs">{about}</span>}
    </RadioGroupPrimitive.Item>
  );
}

function Colors({ palette: p }: { palette: Palette }) {
  return (
    <span
      aria-hidden="true"
      className="mb-2 flex h-10 items-center gap-1.5 overflow-hidden rounded-md border pr-2"
      style={{ background: p.background, borderColor: p.border }}
    >
      <span className="h-full w-4 shrink-0" style={{ background: p.sidebarAccent }} />
      <span className="h-1.5 w-8 rounded-full" style={{ background: p.foreground }} />
      <span className="ml-auto h-4 w-7 rounded-sm" style={{ background: p.primary }} />
      <span className="size-4 rounded-full" style={{ background: p.highlight }} />
    </span>
  );
}

const shapes: Record<string, { box: CSSProperties; fill: CSSProperties; line: CSSProperties }> = {
  classic: {
    box: { border: "1px solid var(--input)", borderRadius: 8 },
    fill: { borderRadius: 5 },
    line: { border: "1px solid var(--input)", borderRadius: 5 },
  },
  folio: {
    box: { borderTop: "2px solid var(--foreground)", borderBottom: "1px solid var(--muted-foreground)" },
    fill: { borderRadius: 1, boxShadow: "inset 0 0 0 1px var(--primary), inset 0 0 0 2px var(--primary-foreground)" },
    line: { border: "1px solid var(--foreground)", borderRadius: 1 },
  },
  "index-card": {
    box: { border: "1px solid var(--muted-foreground)", borderBottomWidth: 4, borderRadius: 6 },
    fill: { borderRadius: 4, boxShadow: "0 2px 0 color-mix(in srgb, var(--primary) 62%, black)" },
    line: { border: "1px solid var(--muted-foreground)", borderRadius: 4, boxShadow: "0 2px 0 var(--muted-foreground)" },
  },
  marker: {
    box: { border: "1px solid var(--muted-foreground)", borderRadius: "12px 12px 12px 2px" },
    fill: { borderRadius: "6px 6px 6px 1px" },
    line: { background: "color-mix(in srgb, var(--marker) 45%, transparent)" },
  },
  pebble: {
    box: { background: "var(--muted)", borderRadius: 14 },
    fill: { borderRadius: 99 },
    line: { background: "color-mix(in srgb, var(--foreground) 14%, var(--muted))", borderRadius: 99 },
  },
};

function Shapes({ design }: { design: string }) {
  const s = shapes[design];
  return (
    <span aria-hidden="true" className="mb-2 flex h-10 items-center gap-1.5 px-2.5" style={s.box}>
      <span className="bg-primary h-4 w-8" style={s.fill} />
      <span className="h-4 w-8" style={s.line} />
    </span>
  );
}
