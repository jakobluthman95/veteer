# 🚀 Setup

Install Veteer, connect what you need, and check it works. Only the first step is required: viewing, finding, checking and writing docs work fully offline.

> 💡 **On a Mac, the desktop app is all you need.** Run the install script in step 1, which installs the app too, then open Veteer. Its first-run setup does the rest: it sets the docs folder and connects your agents. You can also [download the app yourself](#the-desktop-app-optional). The other steps are for the command line.

## Requirements

- **macOS or Linux** (Intel or ARM). That's all you need to view, find, check and write docs.
- **`git`** (optional): used by `vtr share` to upload images, for diffs (`vtr notion diff`, `vtr skill diff`), by `vtr signals`, and by `vtr new` to fill in the repo and branch.
- **To publish** (optional): a Notion token *or* the `ntn` CLI for `vtr notion`, and a GitHub token *or* the `gh` CLI for `vtr share`. See [Notion](notion.md) and [Sharing](sharing.md).

## 1. Install Veteer

Pick one:

- **Install script (recommended):** downloads the right prebuilt binary from the [latest release](https://github.com/jakobluthman95/veteer/releases/latest), checks its checksum and puts it in `~/.local/bin`. On a Mac it also installs the desktop app in **Applications**:

  ```sh
  curl -fsSL https://raw.githubusercontent.com/jakobluthman95/veteer/main/install.sh | sh
  ```

  `VTR_VERSION=v0.1.0` installs a specific version, `VTR_INSTALL_DIR=…` installs `vtr` somewhere else, and `VTR_NO_APP=1` leaves out the Mac app. Put them right before `sh`, as in `… | VTR_NO_APP=1 sh`. You can [read the script](https://github.com/jakobluthman95/veteer/blob/main/install.sh) first.

- **With Go:** `go install github.com/jakobluthman95/veteer@latest` (installs into `~/go/bin`).
- **From source:** `git clone https://github.com/jakobluthman95/veteer.git ~/dev/veteer && cd ~/dev/veteer && make install`.

`vtr --version` shows what you have. The docs folder (`~/dev/md`) and a welcome doc are created the first time you run `vtr`.

If the shell says `vtr: command not found`, put the install folder on your `PATH`:

```sh
echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc
```

## 2. Run the setup

```sh
vtr init
```

It asks for the docs folder, then whether to connect Notion and GitHub. **Both are optional:** answer no and Veteer works fully without them.

- Connecting uploads nothing. It only makes `vtr notion push` and `vtr share` possible later, one doc at a time, and every push or share asks first.
- If you answer yes, paste a token (checked right away) or use the `ntn` / `gh` CLI. If one of those CLIs is already logged in, init says so.

It writes `~/.config/veteer/.env`, readable only by you. Run it again any time, or use `vtr init --edit` to open the file in your editor. See [Configuration](configuration.md).

## 3. Connect your agent

```sh
vtr connect            # the agents on this Mac, and how far each is connected
vtr connect cursor     # instructions, tools and hooks for one agent; shows every change first
```

See [Agents](agents.md) for what each agent gets and the safety settings.

## The desktop app (optional)

On a Mac, the install script in [step 1](#1-install-veteer) installs the app. To download it yourself instead:

1. Download `Veteer-macos.zip` from the [latest release](https://github.com/jakobluthman95/veteer/releases/latest) and unzip it.
2. Move `Veteer.app` to **Applications**.
3. Open it. The app isn't signed by Apple, so macOS blocks it the first time. Go to **System Settings → Privacy & Security**, scroll to the message about Veteer and click **Open Anyway**. You only do this once per version.

The app runs on Apple silicon and Intel Macs, and uses the same docs folder and settings as `vtr`. It carries `vtr` inside it: the first-run setup (and the **Setup** page) installs it in `~/.local/bin` without an admin password, and offers to add that folder to your `PATH`. If you installed `vtr` another way, the app uses that one.

## 4. Check everything

```sh
vtr doctor
```

It's read-only. It checks the settings file, the docs folder, Notion and GitHub access, `git` and the installed skill. `✓` is fine, `·` is information (for example "not set up (optional)"), and `✗` means something is set up but broken. The desktop app shows the same checks under **Setup**.

## Updating

The app looks for a new release every 10 minutes (from v0.7.1). When there is one, **Update to v…** appears at the top of the window: it downloads the release, checks its checksum, replaces the app, updates the `vtr` the app installed in `~/.local/bin`, and restarts. **Settings → Updates** checks right away and links to the release notes. A `vtr` you installed another way is left alone. On the command line, run the install command again (or `go install …@latest`, or `git pull && make install`). Then update each agent:

```sh
vtr connect <agent>
```

It updates the skill and hooks it installed earlier. A skill you changed is left as it is and shown as a difference. Your settings and your docs are never touched by an update.

### From Dogumentor

Veteer was called Dogumentor, and its command was `dgm`. The first time Veteer starts, it takes over your setup:

- **Settings** move from `~/.config/dogumentor` to `~/.config/veteer`. A link stays behind, so older sessions keep working.
- **History and reviews** move from `.dogumentor` to `.veteer` in your docs folder.
- **`DGM_` settings** still work under their old names. `vtr doctor` lists the ones to rename.
- **`dgm`** starts `vtr` once Veteer has installed its command.

Quit Dogumentor first. Then run `vtr connect <agent>` for each agent, which replaces the old tools and hooks, and start new agent sessions. Codex asks you to approve the hooks again. If you changed the `dogumentor` skill, move your changes to the `veteer` skill and delete the old folder.
