// Package devserver finds the commands that start a project's dev server, and
// the servers that run on this computer.
package devserver

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Command starts a dev server.
type Command struct {
	// Folder is where it runs, from the project's folder; "" is that folder.
	Folder string `json:"folder"`
	Script string `json:"script"`
	Run    string `json:"run"`
}

const (
	maxDepth    = 3
	maxPackages = 60
)

var (
	servesPage = regexp.MustCompile(`^(dev|develop|start|serve|preview|storybook)([:._-].*)?$`)
	notServer  = regexp.MustCompile(`(^|[:._-])(ci|build|stop|test|lint)($|[:._-])`)
	plainWord  = regexp.MustCompile(`^[\w:./@-]+$`)
	order      = []string{"dev", "develop", "start", "serve", "storybook", "preview"}
)

type manifest struct {
	Scripts        map[string]string `json:"scripts"`
	PackageManager string            `json:"packageManager"`
}

func readManifest(dir string) (m manifest, ok bool) {
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	return m, err == nil && json.Unmarshal(b, &m) == nil
}

// Commands finds the scripts in a project that look like dev servers, those in
// its own folder first.
func Commands(root string) []Command {
	out := []Command{}
	packages := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if rel != "." {
			if n := d.Name(); strings.HasPrefix(n, ".") || slices.Contains([]string{"node_modules", "vendor", "dist", "build", "target"}, n) {
				return filepath.SkipDir
			}
			if strings.Count(rel, string(filepath.Separator)) >= maxDepth {
				return filepath.SkipDir
			}
		}
		m, ok := readManifest(path)
		if !ok {
			return nil
		}
		if packages++; packages > maxPackages {
			return filepath.SkipAll
		}
		if rel == "." {
			rel = ""
		}
		var names []string
		for name := range m.Scripts {
			if servesPage.MatchString(name) && !notServer.MatchString(name) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return nil
		}
		slices.SortFunc(names, func(a, b string) int {
			if by := rank(a) - rank(b); by != 0 {
				return by
			}
			return strings.Compare(a, b)
		})
		prefix := useNode(path, root) + manager(path, root) + " run "
		for _, name := range names {
			word := name
			if !plainWord.MatchString(name) {
				word = "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
			}
			out = append(out, Command{Folder: rel, Script: name, Run: prefix + word})
		}
		return nil
	})
	slices.SortStableFunc(out, func(a, b Command) int { return depth(a.Folder) - depth(b.Folder) })
	return out
}

func depth(folder string) int {
	if folder == "" {
		return 0
	}
	return 1 + strings.Count(folder, string(filepath.Separator))
}

func rank(script string) int {
	for i, o := range order {
		if script == o {
			return 2 * i
		}
		if strings.HasPrefix(script, o) && !strings.HasPrefix(script, "develop") {
			return 2*i + 1
		}
	}
	return 2 * len(order)
}

// upTo walks from dir up to root, until fn finds something.
func upTo(dir, root string, fn func(dir string) string) string {
	for {
		if found := fn(dir); found != "" || dir == root || dir == filepath.Dir(dir) {
			return found
		}
		dir = filepath.Dir(dir)
	}
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func manager(dir, root string) string {
	found := upTo(dir, root, func(dir string) string {
		if m, ok := readManifest(dir); ok {
			if name, _, _ := strings.Cut(m.PackageManager, "@"); slices.Contains([]string{"pnpm", "yarn", "bun", "npm"}, name) {
				return name
			}
		}
		for _, l := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"package-lock.json", "npm"}} {
			if exists(filepath.Join(dir, l[0])) {
				return l[1]
			}
		}
		return ""
	})
	if found == "" {
		return "npm"
	}
	return found
}

// useNode switches to the Node the project asks for, where nvm is installed.
func useNode(dir, root string) string {
	nvm := os.Getenv("NVM_DIR")
	if nvm == "" {
		home, _ := os.UserHomeDir()
		nvm = filepath.Join(home, ".nvm")
	}
	asks := upTo(dir, root, func(dir string) string {
		if exists(filepath.Join(dir, ".nvmrc")) {
			return dir
		}
		return ""
	})
	if asks == "" || !exists(filepath.Join(nvm, "nvm.sh")) {
		return ""
	}
	return "nvm use && "
}
