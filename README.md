# Veteer

**Your agents do the work. You vet it.**

Veteer is a Mac app for working with coding agents such as Claude Code and Codex. Give them work, follow along while they do it, and review their plans, code and docs in one place.

- **Hand out work:** send a Jira ticket to an agent to investigate, plan or build, and follow it to the merged pull request.
- **Follow along:** run your agents in the built-in terminal, and see who's working, who's done and who needs you.
- **Review:** comment on plans, docs and code changes, and send your comments back to the agent. See changed components before and after, with accessibility checks.
- **Remember:** agents save what they learn as docs on your computer, and search them before new work.
- **Stay in control:** Veteer asks before it publishes a doc to Notion or shares it by link, and code reviews are never posted to GitHub.

Use the agents you already have. Jira, GitHub and Notion are optional.

## Install

On a Mac, run this in Terminal. It installs the app and the `vtr` command:

```sh
curl -fsSL https://raw.githubusercontent.com/jakobluthman95/veteer/main/install.sh | sh
```

Then open Veteer and follow the first-run setup. It connects your agents and chooses a folder for your docs.

**Prefer to download it yourself?** Get `Veteer-macos.zip` from the [latest release](https://github.com/jakobluthman95/veteer/releases/latest), unzip it and move `Veteer.app` to **Applications**. The app isn't signed by Apple, so macOS asks you to [allow it once per version](docs/guide/setup.md#the-desktop-app-optional).

On Linux, or without the app? See [The command line](#the-command-line). Coming from Dogumentor? See [how your setup moves over](docs/guide/setup.md#from-dogumentor).

## What's in the app

| Part | What you do there |
|---|---|
| **Docs** | Read what your agents write, go back to earlier versions, and publish to Notion or share by link |
| **Plan review** | Comment on an agent's plan, then approve it or ask for changes |
| **Code review** | Review changes before or after there's a pull request, or let an agent review them first |
| **Whiteboards** | Draw diagrams together with your agent, and add them to your docs |
| **Terminal** | Run your shell and your agents, and follow the files an agent reads and edits |
| **Tickets** | Read Jira tickets and boards, send tickets to agents and see how far the work is |
| **Browser** | Open pages and dev servers that agents can use while you watch |

In code review, Vue, React and React Native components can be previewed old and new, side by side, and checked for accessibility.

[The desktop app](docs/guide/app.md) describes each part in full.

### What needs an account or another tool

| To use | You need |
|---|---|
| Tickets | Jira Cloud |
| Review requests and importing pull requests | The GitHub CLI (`gh`) |
| Publishing to Notion | A Notion token or the `ntn` CLI |
| Sharing by link | A GitHub token or `gh` |
| The browser | Chrome, Edge, Brave or Chromium |

## Works with your agents

Claude Code, Codex, Cursor, Gemini CLI, Antigravity, VS Code, Devin, OMP and any other MCP client.

Connect them under **Setup** in the app. You see every change to an agent's settings before it's made. Then just ask:

- "Write up these findings."
- "Let me review the plan in Veteer."
- "Check the cart in Veteer's browser."

How much happens by itself, such as plans opening in the app, depends on the agent. [Agents](docs/guide/agents.md) lists what each one gets, and how to make approval something an agent can't skip.

## The command line

`vtr` works on macOS and Linux, with or without the app. It reads, finds and publishes the same docs. To install only `vtr` on a Mac, put `VTR_NO_APP=1` before `sh`.

```sh
curl -fsSL https://raw.githubusercontent.com/jakobluthman95/veteer/main/install.sh | sh
vtr init                 # choose your docs folder; optionally connect Notion and GitHub
vtr connect              # list your agents; vtr connect <agent> sets one up
```

```sh
vtr                      # browse your docs, newest first
vtr find axios fetch     # search earlier docs
vtr notion push doc.md   # publish to Notion (asks first)
vtr share doc.md         # share by secret link (asks first)
vtr help                 # guides for everything else
```

The [setup guide](docs/guide/setup.md) has other ways to install, and how to update.

## Guides

You can also read these under **Help** in the app, or with `vtr help <topic>`.

| Guide | About |
|---|---|
| [Setup](docs/guide/setup.md) | Installing, first setup, updating |
| [The desktop app](docs/guide/app.md) | Every part of the app |
| [Agents](docs/guide/agents.md) | Connecting agents, what each one gets, safety |
| [Writing and finding docs](docs/guide/docs.md) | Templates, search, and checking whether earlier work still holds |
| [Notion](docs/guide/notion.md) | Connecting Notion and publishing |
| [Sharing](docs/guide/sharing.md) | Secret links |
| [Configuration](docs/guide/configuration.md) | Settings and the files Veteer keeps |
| [Troubleshooting](docs/guide/troubleshooting.md) | Common errors and fixes |

Working on Veteer itself? See [CONTRIBUTING.md](CONTRIBUTING.md).
