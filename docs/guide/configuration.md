# ⚙️ Configuration

Veteer reads `~/.config/veteer/.env` (or `$XDG_CONFIG_HOME/veteer/.env`) on start. Real environment variables take priority over the file. All settings are optional.

- **`vtr init`** creates or updates the file interactively. Tokens are typed hidden and checked, and the previous file is backed up to `.env.bak`.
- **`vtr init --edit`** opens it in `$EDITOR`.

| Variable | Default | Effect |
|---|---|---|
| `VTR_DIR` | `~/dev/md` | The docs folder |
| `NOTION_API_TOKEN` | unset | Talk to Notion with this token instead of `ntn` |
| `GITHUB_TOKEN` | unset | Create gists with this token instead of `gh` |
| `VTR_ENV_FILE` | unset | Read settings from this file instead |
| `VTR_REPOS_DIR` | `~/dev` | Where `vtr signals` finds your local clones |
| `VTR_DESKTOP_APP` | unset | The desktop app to start for reviews, if it isn't in Applications |

## Keeping the settings file somewhere else

Point `VTR_ENV_FILE` at it from your shell profile:

```sh
echo 'export VTR_ENV_FILE=~/dev/veteer/.env' >> ~/.zshrc && source ~/.zshrc
```

- It has to be set in your shell; Veteer can't read it from inside a settings file.
- If it's set, the file must exist, otherwise Veteer stops instead of running without your settings.
- An agent working in that folder can read the file unless your agent blocks `.env` files (most agents have a deny list or ignore file for this).

## Files Veteer keeps in the docs folder

| File | Holds |
|---|---|
| `.notion.json` | Which Notion pages Veteer created, and their sync state |
| `.share.json` | Which gists Veteer created |
| `.notion/` | The last pushed version of each page, for diffs |
| `.veteer/history/` | Earlier versions of each doc (last 7 days in full, then one per day, at most 200) |
| `.veteer/reviews/` | Reviews made in the desktop app |

Don't edit these by hand.
