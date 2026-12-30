// Package settings keeps the desktop app's settings in
// ~/.config/dogumentor/settings.json: the repos listed for code review and
// the base-branch rules per repo.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/jakobluthman95/dogumentor/internal/terminal"
)

type Settings struct {
	Repos     []string                     `json:"repos"`
	BaseRules map[string][]codereview.Rule `json:"baseRules"`
	// SetupDone: the app's first-run setup was finished or skipped.
	SetupDone bool `json:"setupDone,omitempty"`
	// PRWatch says which review requests the app checks for.
	PRWatch PRWatch `json:"prWatch"`
	// Terminal is how the app's terminals look and which shell they start.
	Terminal Terminal `json:"terminal,omitzero"`
}

// Terminal holds the choices for the app's terminals.
type Terminal struct {
	// Look is copied from the user's own terminal app; nil follows the theme.
	Look *terminal.Look `json:"look,omitempty"`
	// Chosen: a look was picked, so none is copied on the first start.
	Chosen bool `json:"chosen,omitempty"`
	// FontSize overrides the look's size; 0 keeps it.
	FontSize float64 `json:"fontSize,omitempty"`
	// Shell is the path of the shell to start; "" is the login shell.
	Shell string `json:"shell,omitempty"`
	// Last is the agent started last, to start it again with one click.
	Last *TerminalStart `json:"last,omitempty"`
	// Quiet turns off notifications about agents in the terminals.
	Quiet bool `json:"quiet,omitempty"`
	// Still turns off the glow around a terminal that shows what its agent does.
	Still bool `json:"still,omitempty"`
	// Snippets are the saved prompts; nil means the ones Dogumentor comes with.
	Snippets []Snippet `json:"snippets,omitzero"`
}

// Snippet is a saved prompt. {project}, {branch} and {ticket} in its text are
// filled in when it's used.
type Snippet struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// TerminalStart is an agent and the folder it was started in.
type TerminalStart struct {
	Agent string `json:"agent"`
	Dir   string `json:"dir"`
}

// PRWatch is which pull requests the app tells the user about when they're
// asked to review them. Nothing is checked until Repos has an entry.
type PRWatch struct {
	// Minutes between checks; 0 means DefaultPRInterval.
	Minutes int           `json:"minutes,omitempty"`
	Repos   []PRWatchRepo `json:"repos"`
	// Notify: send a desktop notification for each new request.
	Notify *bool `json:"notify,omitempty"`
}

// PRWatchRepo is one watched repo, "owner/name", and the branches its PRs
// must be about to be merged into (globs such as "release/*"; empty: any).
type PRWatchRepo struct {
	Repo  string   `json:"repo"`
	Bases []string `json:"bases"`
}

const DefaultPRInterval = 10

// Interval is how often to check, clamped to 2 minutes to a day.
func (w PRWatch) Interval() int {
	if w.Minutes <= 0 {
		return DefaultPRInterval
	}
	return min(max(w.Minutes, 2), 24*60)
}

// Notifies reports whether new requests should send a notification.
func (w PRWatch) Notifies() bool { return w.Notify == nil || *w.Notify }

var mu sync.Mutex

func path() string { return filepath.Join(setup.ConfigDir(), "settings.json") }

// Load reads the settings; a missing file gives empty settings.
func Load() (*Settings, error) {
	mu.Lock()
	defer mu.Unlock()
	return load()
}

func load() (*Settings, error) {
	s := &Settings{Repos: []string{}, BaseRules: map[string][]codereview.Rule{}}
	b, err := os.ReadFile(path())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, err
	}
	if s.Repos == nil {
		s.Repos = []string{}
	}
	if s.BaseRules == nil {
		s.BaseRules = map[string][]codereview.Rule{}
	}
	if s.PRWatch.Repos == nil {
		s.PRWatch.Repos = []PRWatchRepo{}
	}
	return s, nil
}

// Update changes the settings under a lock and saves them.
func Update(fn func(*Settings)) (*Settings, error) {
	mu.Lock()
	defer mu.Unlock()
	s, err := load()
	if err != nil {
		return nil, err
	}
	fn(s)
	slices.Sort(s.Repos)
	s.Repos = slices.Compact(s.Repos)
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path()), 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path()), ".settings-*")
	if err != nil {
		return nil, err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, err
	}
	tmp.Close()
	if err := os.Rename(tmp.Name(), path()); err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	return s, nil
}
