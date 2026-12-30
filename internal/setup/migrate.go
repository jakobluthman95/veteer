package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jakobluthman95/veteer/internal/gitx"
	"github.com/jakobluthman95/veteer/internal/history"
	"github.com/jakobluthman95/veteer/internal/term"
)

// Veteer was called mdv first and Dogumentor (dgm) after that. These moves
// carry an older setup over once: they only run when the old location exists
// and the new one doesn't, and never overwrite anything.

const (
	dogumentorConfig = "dogumentor"
	prImportsFile    = "pr-imports.json"
)

var (
	legacyEnvKey     = regexp.MustCompile(`(?m)^(\s*(?:export\s+)?)MDV_`)
	dogumentorEnvKey = regexp.MustCompile(`(?m)^(\s*(?:#\s*)?(?:export\s+)?)DGM_`)
)

// AdoptOldEnv makes DGM_ variables from the environment count as their VTR_
// names, unless those are set too.
func AdoptOldEnv() {
	for _, kv := range os.Environ() {
		key, value, _ := strings.Cut(kv, "=")
		name, ok := strings.CutPrefix(key, "DGM_")
		if !ok {
			continue
		}
		if _, set := os.LookupEnv("VTR_" + name); !set {
			os.Setenv("VTR_"+name, value)
		}
	}
}

// MigrateConfig moves an older name's settings to Veteer's. Call it before
// loading the settings file.
func MigrateConfig() []string {
	AdoptOldEnv()
	return append(migrateDogumentorConfig(), migrateMdvConfig()...)
}

// migrateDogumentorConfig moves ~/.config/dogumentor to ~/.config/veteer. A
// link stays behind, so paths other programs saved and sessions that still
// run the old version keep working.
func migrateDogumentorConfig() []string {
	base := configBase()
	if base == "" {
		return nil
	}
	oldDir, newDir := filepath.Join(base, dogumentorConfig), ConfigDir()
	info, err := os.Lstat(oldDir)
	if err != nil || !info.IsDir() || exists(newDir) {
		return nil
	}
	if err := os.Rename(oldDir, newDir); err != nil {
		return []string{"couldn't move Dogumentor's settings: " + err.Error()}
	}
	notes := []string{fmt.Sprintf("moved Dogumentor's settings from %s to %s", term.Tildify(oldDir), term.Tildify(newDir))}
	if err := os.Symlink(newDir, oldDir); err != nil {
		notes = append(notes, "couldn't leave a link at "+term.Tildify(oldDir)+": "+err.Error())
	}
	env := filepath.Join(newDir, ".env")
	if b, err := os.ReadFile(env); err == nil {
		if err := replaceFile(env, dogumentorEnvKey.ReplaceAll(b, []byte("${1}VTR_"))); err != nil {
			notes = append(notes, "couldn't rename the settings in "+term.Tildify(env)+": "+err.Error())
		}
	}
	if err := moveWorktrees(oldDir, newDir); err != nil {
		notes = append(notes, "couldn't update the imported pull requests: "+err.Error())
	}
	return notes
}

// moveWorktrees points the imported pull requests, and git, at the
// worktrees' new place.
func moveWorktrees(oldDir, newDir string) error {
	file := filepath.Join(newDir, prImportsFile)
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var imports map[string]map[string]any
	if err := json.Unmarshal(b, &imports); err != nil {
		return err
	}
	bySource := map[string][]string{}
	for _, imp := range imports {
		wt, _ := imp["worktree"].(string)
		rel, ok := strings.CutPrefix(wt, oldDir+string(filepath.Separator))
		if !ok {
			continue
		}
		wt = filepath.Join(newDir, rel)
		imp["worktree"] = wt
		if source, _ := imp["source"].(string); source != "" && exists(wt) {
			bySource[source] = append(bySource[source], wt)
		}
	}
	out, err := json.MarshalIndent(imports, "", "  ")
	if err != nil {
		return err
	}
	if err := replaceFile(file, out); err != nil {
		return err
	}
	var failed []error
	for source, worktrees := range bySource {
		if _, err := gitx.Git(source, append([]string{"worktree", "repair"}, worktrees...)...); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func replaceFile(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// migrateMdvConfig moves mdv's settings file (~/.config/mdv/.env) to
// Veteer's, renaming its MDV_ settings to VTR_.
func migrateMdvConfig() []string {
	base := configBase()
	if base == "" || EnvFileExplicit() {
		return nil
	}
	oldFile := filepath.Join(base, "mdv", ".env")
	newFile := ConfigEnvFile()
	b, err := os.ReadFile(oldFile)
	if err != nil || exists(newFile) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(newFile), 0o700); err != nil {
		return []string{"couldn't move mdv's settings: " + err.Error()}
	}
	if err := os.WriteFile(newFile, legacyEnvKey.ReplaceAll(b, []byte("${1}VTR_")), 0o600); err != nil {
		return []string{"couldn't move mdv's settings: " + err.Error()}
	}
	_ = os.Remove(oldFile)
	removeIfEmpty(filepath.Dir(oldFile))
	return []string{fmt.Sprintf("moved mdv's settings from %s to %s", term.Tildify(oldFile), term.Tildify(newFile))}
}

// MigrateDocsDir moves an older name's data folder in the docs folder
// (history and reviews) to Veteer's. Old sockets are dropped.
func MigrateDocsDir(docsDir string) []string {
	var notes []string
	for _, l := range []struct{ dir, app string }{{history.DogumentorDataDir, "Dogumentor"}, {history.LegacyDataDir, "mdv"}} {
		notes = append(notes, migrateDataDir(docsDir, l.dir, l.app)...)
	}
	return notes
}

func migrateDataDir(docsDir, oldName, app string) []string {
	oldDir := filepath.Join(docsDir, oldName)
	newDir := filepath.Join(docsDir, history.DataDir)
	entries, err := os.ReadDir(oldDir)
	if err != nil || exists(newDir) {
		return nil
	}
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		return []string{"couldn't move " + app + "'s data: " + err.Error()}
	}
	var failed []string
	for _, e := range entries {
		from := filepath.Join(oldDir, e.Name())
		if strings.HasSuffix(e.Name(), ".sock") || e.Type()&os.ModeSocket != 0 {
			_ = os.Remove(from)
			continue
		}
		if err := os.Rename(from, filepath.Join(newDir, e.Name())); err != nil {
			failed = append(failed, e.Name())
		}
	}
	removeIfEmpty(oldDir)
	if len(failed) > 0 {
		return []string{fmt.Sprintf("moved %s's data to %s, except %s (still in %s)",
			app, term.Tildify(newDir), strings.Join(failed, ", "), term.Tildify(oldDir))}
	}
	return []string{fmt.Sprintf("moved %s's data (history, reviews) from %s to %s", app, term.Tildify(oldDir), term.Tildify(newDir))}
}

// LegacyEnvVars lists MDV_ variables still set, with what replaced them.
func LegacyEnvVars() []string {
	var out []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, "MDV_") {
			out = append(out, key+" (now VTR_"+strings.TrimPrefix(key, "MDV_")+")")
		}
	}
	return out
}

// OldEnvVars lists DGM_ variables still set. They work, under their new names.
func OldEnvVars() []string {
	var out []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if name, ok := strings.CutPrefix(key, "DGM_"); ok {
			out = append(out, key+" (now VTR_"+name+")")
		}
	}
	return out
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return !errors.Is(err, os.ErrNotExist)
}

func removeIfEmpty(dir string) {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
		_ = os.Remove(dir)
	}
}
