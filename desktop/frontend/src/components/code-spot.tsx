import { useEffect, useMemo, type RefObject } from "react";
import { File, type FileOptions, type SelectedLineRange } from "@pierre/diffs/react";
import { useTheme } from "next-themes";
import { diffThemes, diffThemeType } from "@/lib/diff-theme";

/** Lines to point out in a file. The key tells one visit to them from the next. */
export type Spot = { start: number; end: number; key: string };

/** Scrolls the marked lines into view once they're drawn, for each new key. */
export function useScrollToSpot(box: RefObject<HTMLElement | null>, key: string | undefined) {
  useEffect(() => {
    if (!key) return;
    let tries = 0;
    let timer: ReturnType<typeof setTimeout>;
    const look = () => {
      const scroller = box.current?.closest("[data-code-scroll]");
      const line = [...(box.current?.querySelectorAll("*") ?? [])].map((el) => el.shadowRoot?.querySelector("[data-line][data-selected-line]")).find(Boolean);
      if (scroller && line) {
        const view = scroller.getBoundingClientRect();
        scroller.scrollTop += line.getBoundingClientRect().top - view.top - view.height / 3;
      } else if (tries++ < 20) timer = setTimeout(look, 50);
    };
    timer = setTimeout(look, 0);
    return () => clearTimeout(timer);
  }, [box, key]);
}

/** A file as it is, without a comparison. */
export function PlainCode({ path, text, spot }: { path: string; text: string; spot?: Spot }) {
  const { resolvedTheme } = useTheme();
  const file = useMemo(() => ({ name: path, contents: text }), [path, text]);
  const options = useMemo<FileOptions<undefined, undefined>>(
    () => ({ theme: diffThemes, themeType: diffThemeType(resolvedTheme), disableFileHeader: true, overflow: "scroll" }),
    [resolvedTheme],
  );
  const start = spot?.start;
  const end = spot?.end;
  const selected = useMemo<SelectedLineRange | null>(() => (start && end ? { start, end } : null), [start, end]);
  return (
    <div className="dgm-diff">
      <File file={file} options={options} selectedLines={selected} />
    </div>
  );
}
