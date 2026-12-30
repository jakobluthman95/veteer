import { Fragment, useEffect } from "react";
import { AgentIcon, AddIcon, CrossIcon, FolderIcon, ProjectIcon, TerminalIcon } from "@/components/icons";
import { confirmStop } from "@/components/terminal-guard";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { TerminalState } from "@/components/terminal-state";
import { ProjectChip } from "@/components/terminal-pane";
import type { RepoStatus } from "@/lib/api";
import { dropProps } from "@/lib/terminal-context";
import { shortPath, terminalName } from "@/lib/terminal-look";
import { closeTerminal, openTerminal, refreshTerminals, selectTerminal, useTerminals, type TerminalTab } from "@/lib/terminals";

export async function askToClose(tab: TerminalTab) {
  if (await confirmStop("Close this terminal?", "Close", tab.command ? [tab.command] : [])) closeTerminal(tab.key);
}

export function TerminalList({ repos, shown, onShow }: { repos: RepoStatus[]; shown: boolean; onShow: () => void }) {
  const { tabs, active, options } = useTerminals();
  const home = options?.home ?? "";

  useEffect(() => {
    const timer = setInterval(() => !document.hidden && void refreshTerminals(), 2000);
    return () => clearInterval(timer);
  }, []);

  const open = (dir = "", agent = "") => {
    onShow();
    void openTerminal(dir, agent);
  };
  const agents = options?.agents ?? [];
  const last = options?.last;
  const lastAgent = agents.find((a) => a.id === last?.agent);
  const places = [{ name: "Home folder", path: "", icon: FolderIcon }, ...repos.map((r) => ({ name: r.name, path: r.path, icon: ProjectIcon }))];

  return (
    <SidebarGroup>
      <SidebarGroupLabel>Terminals</SidebarGroupLabel>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <SidebarGroupAction title="New terminal">
            <AddIcon />
            <span className="sr-only">New terminal</span>
          </SidebarGroupAction>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="max-h-96 w-56 overflow-y-auto" onCloseAutoFocus={(e) => e.preventDefault()}>
          {last && lastAgent && (
            <>
              <DropdownMenuItem onSelect={() => open(last.dir, last.agent)} title={last.dir}>
                <AgentIcon />
                <span className="grid min-w-0">
                  <span className="truncate">{lastAgent.label}</span>
                  <span className="text-muted-foreground truncate text-xs">{last.dir === home ? "Home folder" : last.dir.split("/").pop()}</span>
                </span>
              </DropdownMenuItem>
              <DropdownMenuSeparator />
            </>
          )}
          {places.map((p, i) => (
            <Fragment key={p.path}>
              {agents.length === 0 ? (
                <DropdownMenuItem onSelect={() => open(p.path)} title={p.path}>
                  <p.icon />
                  <span className="truncate">{p.name}</span>
                </DropdownMenuItem>
              ) : (
                <DropdownMenuSub>
                  <DropdownMenuSubTrigger title={p.path}>
                    <p.icon />
                    <span className="truncate">{p.name}</span>
                  </DropdownMenuSubTrigger>
                  <DropdownMenuSubContent>
                    <DropdownMenuItem onSelect={() => open(p.path)}>
                      <TerminalIcon />
                      Terminal
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    {agents.map((a) => (
                      <DropdownMenuItem key={a.id} onSelect={() => open(p.path, a.id)}>
                        <AgentIcon />
                        {a.label}
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuSubContent>
                </DropdownMenuSub>
              )}
              {i === 0 && repos.length > 0 && <DropdownMenuSeparator />}
            </Fragment>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
      <SidebarGroupContent>
        <SidebarMenu>
          {tabs.map((t) => (
            <SidebarMenuItem key={t.key} {...dropProps(t, onShow)}>
              <SidebarMenuButton
                isActive={shown && active === t.key}
                onClick={() => {
                  selectTerminal(t.key);
                  onShow();
                }}
                title={t.dir}
                className="h-auto py-1.5"
              >
                {t.agent ? <AgentIcon /> : <TerminalIcon className={t.ended ? "opacity-50" : ""} />}
                <span className="grid min-w-0">
                  <span className="truncate">{terminalName(t, home)}</span>
                  <span className="text-muted-foreground truncate text-xs">
                    {t.agent && <TerminalState tab={t} after=" · " />}
                    {t.ended ? "Ended" : t.agent || t.command ? shortPath(t.dir, home) : t.shell}
                  </span>
                  <ProjectChip dir={t.dir} />
                </span>
              </SidebarMenuButton>
              <SidebarMenuAction showOnHover title="Close terminal" onClick={() => void askToClose(t)}>
                <CrossIcon />
                <span className="sr-only">Close {terminalName(t, home)}</span>
              </SidebarMenuAction>
            </SidebarMenuItem>
          ))}
          {tabs.length === 0 && (
            <SidebarMenuItem>
              <SidebarMenuButton onClick={() => open()} className="text-muted-foreground">
                <AddIcon />
                <span>New terminal</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          )}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}
