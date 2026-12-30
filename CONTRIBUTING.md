# Contributing to Veteer

## Building

```sh
make build            # ./vtr
make install          # ~/.local/bin/vtr
go test ./... && go vet ./... && gofmt -l .
```

Needs Go 1.27+ and `make`.

### Desktop app

Needs the Wails CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`), Node 24 (`nvm use` in `desktop/frontend`) and pnpm.

```sh
make desktop-dev      # live-reloading dev build (watches desktop/ only; restart it after changes in internal/)
make desktop          # desktop/bin/Veteer
make desktop-install  # desktop/bin/Veteer.app, copied to ~/Applications
cd desktop/frontend && pnpm test
```

## Layout

| Folder | Contents |
|---|---|
| `main.go`, `embed.go` | CLI entry; embeds `.env.example` for `vtr init` |
| `skills/` | The bundled agent skill (`skills/veteer/`), embedded by `skills/embed.go` so the CLI and the app both have it |
| `docs/guide/` | The user guides: shown by `vtr help`, the desktop app's Help view, and on GitHub |
| `internal/docs/` | Doc files: paths, agent index (YAML frontmatter), doc types, titles, local images, hashes |
| `internal/guide/` | `vtr help`: the embedded guides |
| `internal/term/` | Terminal helpers: prompts, links, shared styles, JSON output |
| `internal/gitx/` | Running `git` and `gh`, diffs, git context for `vtr new` |
| `internal/version/` | `vtr --version` |
| `internal/render/` | Terminal rendering (Glamour), HTML rendering for the app, Notion-flavored Markdown fallbacks |
| `internal/search/` | `vtr find`; resolving tickets and doc paths, regression warnings |
| `internal/safeguard/` | `vtr signals` and `vtr impact` |
| `internal/check/` | `vtr check`, and the warnings `push` and `share` print |
| `internal/history/` | Snapshots of earlier doc versions in `<docs>/.veteer/history/` |
| `internal/agents/` | The one list of agents: where each keeps skills, MCP config and hooks, and what it supports |
| `internal/connect/` | `vtr connect` / `disconnect`: skill, MCP and hooks for one agent, planned and applied together |
| `internal/review/` | `vtr review`: reviews in the app, the hook adapters per agent, image attachments, the app's socket client, Orca delivery |
| `internal/mcpserve/` | `vtr mcp`: the MCP server (review, search and doc tools) and `vtr mcp install` |
| `internal/codereview/` | Code review: changes against the base branch, PR comments, snapshots of folders that aren't git repos |
| `internal/jsonedit/` | Editing JSON config files while keeping their key order |
| `internal/notion/` | `vtr notion`: sync state, diffs, API or `ntn` backends, databases, image uploads |
| `internal/ghcli/` | Running the GitHub CLI with its own login (tokens left out), and checking it's installed and logged in |
| `internal/pr-review/` (package `prreview`) | Review requests: finding them with gh, importing a PR into a worktree, static checks, agent reviews (steps, verdict, applying suggestions) |
| `internal/jira/` | Jira for the app's Tickets page: signing in to Atlassian, the login in the keychain, reading tickets and boards through Atlassian's MCP server, and the few changes a user can make |
| `internal/tickets/` | Sending tickets to agents: the worktree or branch, the request files, what was sent, and how far the work is |
| `internal/browser/` | The app's browser: running Chrome in the background, pictures of the page, input, picking elements, reading a page as text |
| `internal/browse/` | `vtr browser`, and the requests agents send to the app's browser |
| `internal/devserver/` | Finding the scripts that start a project's dev server, and the servers that run on this computer |
| `internal/share/` | `vtr share`: gists via the GitHub API or `gh` |
| `internal/skill/`, `skills/veteer/` | The bundled agent skill and `vtr skill` |
| `internal/setup/` | `vtr init`, `vtr doctor`, `vtr new`, settings loading, moving an old Dogumentor or mdv setup, the first-run docs folder and its `welcome.md` |
| `internal/viewer/` | Terminal UI (Bubble Tea) |
| `desktop/` | Desktop app (Wails v3, React, shadcn/ui) |
| `contrib/hooks/veteer-guard.sh` | Optional agent hook that forces approval for agent writes |
| `install.sh`, `.goreleaser.yaml`, `.github/workflows/release.yml` | Install script and release pipeline |

## How the pieces fit

- **Writes are split into plan and apply.** Plan runs every check and writes nothing; apply checks again (file hash, sync state, edits in Notion) and refuses if anything changed. The CLI asks `[y/N]` between the two; the app shows a dialog.
- **Desktop app:** a Wails v3 window over the same Go packages as the CLI. It watches the docs folder with fsnotify, records history versions on save, and reads `PATH` from your login shell so `ntn` and `gh` work when started from Finder.
- **Reviews:** the app listens on a unix socket in `~/.config/veteer/` (named after a hash of the docs folder). The plan hook and `vtr review <doc>` wait on it until you decide; the MCP server submits reviews and polls for the decision, and stays registered while the agent runs, so its open reviews close when it exits. Reviews are stored in `<docs>/.veteer/reviews/`.
- **Guides** live in `docs/guide/` as Markdown, embedded in the binary. Link between them with relative links (`[Notion](notion.md)`); link to repo files with absolute GitHub URLs, so links work on GitHub, in the app and in the terminal.

## Releasing

Push a version tag and GitHub Actions does the rest. GoReleaser builds macOS and Linux binaries and publishes a GitHub Release, which `install.sh` picks up.

```sh
git tag v0.1.0 && git push origin v0.1.0
```

To try the pipeline locally without publishing: `go run github.com/goreleaser/goreleaser/v2@v2.12.7 release --snapshot --clean` (output in `dist/`).
