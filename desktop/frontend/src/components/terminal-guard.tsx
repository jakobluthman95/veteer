import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { TerminalService } from "@/lib/api";

type Question = { title: string; action: string; programs: string[]; answer: (yes: boolean) => void };

let ask: ((q: Question) => void) | null = null;

/** Asks before doing something that stops the programs running in terminals. Without any, the answer is yes. */
export async function confirmStop(title: string, action: string, programs?: string[]): Promise<boolean> {
  const running = programs ?? (await TerminalService.Running().catch(() => null)) ?? [];
  if (running.length === 0 || !ask) return true;
  return new Promise((answer) => ask!({ title, action, programs: running, answer }));
}

export function TerminalGuard() {
  const [question, setQuestion] = useState<Question | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    ask = (q) => {
      setQuestion((old) => {
        old?.answer(false);
        return q;
      });
      setOpen(true);
    };
    const off = Events.On("terminal:quit", async () => {
      if (await confirmStop("Quit Dogumentor?", "Quit")) void TerminalService.QuitAnyway();
    });
    return () => {
      ask = null;
      off();
    };
  }, []);

  const done = (yes: boolean) => {
    question?.answer(yes);
    setOpen(false);
  };
  const names = [...new Set(question?.programs)];

  return (
    <AlertDialog open={open} onOpenChange={(o) => !o && done(false)}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{question?.title}</AlertDialogTitle>
          <AlertDialogDescription>
            This stops what's running in the terminal: <b>{names.join(", ")}</b>.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction onClick={() => done(true)}>{question?.action}</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
