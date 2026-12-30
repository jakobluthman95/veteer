package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jakobluthman95/veteer/internal/board"
	"github.com/jakobluthman95/veteer/internal/browse"
	"github.com/jakobluthman95/veteer/internal/check"
	"github.com/jakobluthman95/veteer/internal/connect"
	"github.com/jakobluthman95/veteer/internal/docs"
	"github.com/jakobluthman95/veteer/internal/guide"
	"github.com/jakobluthman95/veteer/internal/mcpserve"
	"github.com/jakobluthman95/veteer/internal/notion"
	"github.com/jakobluthman95/veteer/internal/review"
	"github.com/jakobluthman95/veteer/internal/safeguard"
	"github.com/jakobluthman95/veteer/internal/search"
	"github.com/jakobluthman95/veteer/internal/setup"
	"github.com/jakobluthman95/veteer/internal/share"
	"github.com/jakobluthman95/veteer/internal/skill"
	ver "github.com/jakobluthman95/veteer/internal/version"
	"github.com/jakobluthman95/veteer/internal/viewer"
)

// version is set at build time by GoReleaser and make install
// (-ldflags "-X main.version=..."). go install builds fall back to the module
// version Go records in the binary.
var version = ""

const usage = `Veteer — docs for you and your coding agent

Usage:
  vtr              browse .md files in the docs folder (%s)
  vtr <file.md>    open a single file (relative or absolute path, ~ supported)
  vtr --dir        print the docs folder path
  vtr new ...      start a doc from a template (see vtr new --help)
  vtr check ...    check docs against the agent-index and template rules
  vtr find ...     find docs by agent index and text (see vtr find --help)
  vtr signals ...  look for signs that a doc's work regressed (see vtr signals --help)
  vtr impact ...   list the docs that build on a doc (see vtr impact --help)
  vtr notion ...   sync docs to Notion (API token or ntn CLI; see vtr notion --help)
  vtr share ...    share a doc by secret link (GitHub gist; see vtr share --help)
  vtr review ...   review docs and plans in the desktop app (see vtr review --help)
  vtr board ...    whiteboards (Excalidraw) in the docs folder (see vtr board --help)
  vtr browser ...  the browser in the desktop app, for agents (see vtr browser --help)
  vtr connect ...  set up an agent: skill, MCP server and hooks (see vtr connect --help)
  vtr mcp ...      MCP server for agents: reviews and doc search (see vtr mcp --help)
  vtr docs own <file>  let agents update an existing doc through MCP (update_doc)
  vtr skill ...    print, diff or install the veteer agent skill (see vtr skill --help)
  vtr init         set up tokens and the docs folder (~/.config/veteer/.env)
  vtr doctor       check the setup (docs folder, Notion and GitHub access)
  vtr help [topic] guides: setup, agents, notion, sharing, app, troubleshooting, …
  vtr --version    print the version
  vtr -h, --help   show this help

Set VTR_DIR to use a different docs folder. Settings (VTR_DIR, NOTION_API_TOKEN,
GITHUB_TOKEN) can also go in ~/.config/veteer/.env, or in any file named by
VTR_ENV_FILE; see .env.example.

Keys:
  ↑/↓ j/k, mouse wheel   scroll / move
  PgUp/PgDn, space, b    page
  u/d                    half page
  g/G                    top / bottom
  /                      filter (list)
  enter                  open file
  r                      reload file
  esc, backspace         back to list
  q, ctrl+c              quit
`

func main() {
	ver.Set(version)
	setup.SetEnvTemplate(envTemplate)

	// Asking for the version must not move an older setup.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "--version", "version":
			fmt.Println("vtr", ver.Get())
			return
		}
	}

	for _, note := range setup.MigrateConfig() {
		fmt.Fprintln(os.Stderr, "vtr:", note)
	}
	if err := setup.LoadEnvFile(setup.ConfigEnvFile()); err != nil {
		if setup.EnvFileExplicit() {
			fail(fmt.Errorf("VTR_ENV_FILE: %w", err))
		}
		fail(fmt.Errorf("reading %s: %w", setup.ConfigEnvFile(), err))
	}
	dir, err := docs.Dir()
	if err != nil {
		fail(err)
	}
	for _, note := range setup.MigrateDocsDir(dir) {
		fmt.Fprintln(os.Stderr, "vtr:", note)
	}

	args := os.Args[1:]
	if len(args) > 0 && args[0] == "notion" {
		if err := notion.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "init" {
		if err := setup.Init(args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "doctor" {
		if err := setup.Doctor(dir); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "new" {
		if err := setup.New(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "check" {
		if err := check.Run(dir, args[1:]); err != nil {
			if errors.Is(err, check.ErrFailed) {
				os.Exit(1)
			}
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "find" {
		if err := search.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "signals" {
		if err := safeguard.RunSignals(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "impact" {
		if err := safeguard.RunImpact(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "skill" {
		if err := skill.Run(args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "help" {
		if err := guide.Run(args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "docs" {
		if len(args) != 3 || args[1] != "own" {
			fail(errors.New("usage: vtr docs own <file>   let agents update this doc through update_doc (MCP)"))
		}
		_, rel, err := docs.ResolveDoc(dir, args[2])
		if err != nil {
			fail(err)
		}
		if err := docs.MarkCreated(dir, rel, "vtr docs own"); err != nil {
			fail(err)
		}
		fmt.Println("Agents can now update", filepath.ToSlash(rel), "through update_doc.")
		return
	}
	if len(args) > 0 && (args[0] == "connect" || args[0] == "disconnect") {
		exe, err := mcpserve.Executable()
		if err != nil {
			fail(err)
		}
		if err := connect.Run(dir, exe, args[0] == "disconnect", args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "mcp" {
		if err := mcpserve.Run(dir, ver.Get(), args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "review" {
		if err := review.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "board" {
		if err := board.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "browser" {
		if err := browse.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 0 && args[0] == "share" {
		if err := share.Run(dir, args[1:]); err != nil {
			fail(err)
		}
		return
	}
	if len(args) > 1 {
		fail(errors.New("expected at most one argument (see vtr --help)"))
	}

	var file string
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Printf(usage, dir)
			return
		case "--dir":
			fmt.Println(dir)
			return
		}
		if file, err = docs.ResolveFile(args[0]); err != nil {
			fail(err)
		}
	}

	if err := setup.EnsureDocsDir(dir); err != nil {
		fail(err)
	}

	if err := viewer.Run(dir, file); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "vtr:", err)
	os.Exit(1)
}
