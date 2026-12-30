import { useEffect, useState } from "react";
import { toast } from "sonner";
import {
  AttentionIcon,
  InfoIcon,
  LoadingIcon,
  PassedIcon,
  RefreshIcon,
} from "@/components/icons";
import { Button } from "@/components/ui/button";
import { errorMessage, GitHubState, PRService, type GitHubStatus } from "@/lib/api";

export const ghFeatures = ["Review requests", "Importing pull requests", "Agent PR reviews"];

export function GitHubCliCard({ compact = false }: { compact?: boolean }) {
  const [status, setStatus] = useState<GitHubStatus | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    PRService.GitHub().then((s) => (s.state ? setStatus(s) : check()));
  }, []);

  async function check() {
    setBusy(true);
    try {
      setStatus(await PRService.CheckGitHub());
    } catch (err) {
      toast.error(errorMessage(err));
    } finally {
      setBusy(false);
    }
  }

  const ready = status?.state === GitHubState.Ready;
  return (
    <div data-slot="card" className="grid gap-3 rounded-lg border p-4 text-sm">
      <div className="flex items-start gap-3">
        {!status ? (
          <LoadingIcon className="text-muted-foreground mt-0.5 size-4 shrink-0 animate-spin" />
        ) : ready ? (
          <PassedIcon className="text-success mt-0.5 size-4 shrink-0" />
        ) : status.state === GitHubState.Missing ? (
          <InfoIcon className="text-muted-foreground mt-0.5 size-4 shrink-0" />
        ) : (
          <AttentionIcon className="text-warning mt-0.5 size-4 shrink-0" />
        )}
        <div className="grid min-w-0 flex-1 gap-1">
          <span className="font-medium">GitHub CLI (gh)</span>
          <span className="text-muted-foreground">
            {ready ? (
              <>
                Logged in as <b className="text-foreground">{status.login}</b>.
              </>
            ) : status?.state === GitHubState.Missing ? (
              "Not installed."
            ) : status?.state === GitHubState.LoggedOut ? (
              "Installed, but not logged in."
            ) : status ? (
              status.detail
            ) : (
              "Checking…"
            )}{" "}
            {!compact && (
              <>
                These need the <code>gh</code> CLI itself (a token isn&apos;t enough), and stay off until it&apos;s
                logged in: review requests, importing pull requests and agent PR reviews.
              </>
            )}
          </span>
          {compact && (
            <span className="text-muted-foreground">
              Needed for: {ghFeatures.join(" · ")}. A token isn&apos;t enough for these.
            </span>
          )}
        </div>
        <Button variant="outline" size="sm" onClick={check} disabled={busy} className="shrink-0">
          {busy ? <LoadingIcon className="animate-spin" /> : <RefreshIcon />}
          Check again
        </Button>
      </div>
      {status && !ready && (
        <div className="bg-muted grid gap-1 rounded-md p-3 font-mono text-xs">
          {status.state === GitHubState.Missing && <span>brew install gh</span>}
          <span>gh auth login</span>
        </div>
      )}
    </div>
  );
}
