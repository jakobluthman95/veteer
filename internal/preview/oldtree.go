package preview

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// DepChange is a package that a component uses in another version than
// before the change. From is "" when it's new, and To when it's removed.
type DepChange struct {
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

var dependencyFiles = map[string]bool{
	"package.json": true, "pnpm-lock.yaml": true, "pnpm-workspace.yaml": true, "package-lock.json": true, "npm-shrinkwrap.json": true,
	"yarn.lock": true, "bun.lock": true, "bun.lockb": true, ".yarnrc.yml": true, ".npmrc": true,
}

// DependencyFile reports whether a changed file can change which packages
// a project uses.
func DependencyFile(p string) bool {
	return dependencyFiles[path.Base(p)] || strings.HasSuffix(p, ".patch")
}

// oldTreeAge is how long the old version of a repo is kept unused.
const oldTreeAge = 14 * 24 * time.Hour

var oldTreeLock sync.Mutex

// OldTree returns the repo in root as it was at commit, in a folder of
// Dogumentor's own, so the old version can run with the packages of then.
// The repo itself isn't touched.
func OldTree(root, commit string) (string, error) {
	oldTreeLock.Lock()
	defer oldTreeLock.Unlock()
	root = filepath.Clean(root)
	all := filepath.Join(dir(), "old")
	home := filepath.Join(all, Hash(root+"\x00"+commit))
	tree, done := filepath.Join(home, filepath.Base(root)), filepath.Join(home, ".ready")
	if !fileExists(done) {
		if err := os.RemoveAll(home); err != nil {
			return "", err
		}
		if err := os.MkdirAll(tree, 0o700); err != nil {
			return "", err
		}
		if err := checkout(root, commit, tree, filepath.Join(home, "index")); err != nil {
			_ = os.RemoveAll(home)
			return "", fmt.Errorf("getting the code from before the change: %w", err)
		}
		if err := os.WriteFile(done, nil, 0o600); err != nil {
			return "", err
		}
		dropOldTrees(all, home)
	}
	now := time.Now()
	_ = os.Chtimes(done, now, now)
	copyIgnored(root, tree)
	return filepath.EvalSymlinks(tree)
}

// checkout writes commit's files to tree through an index of its own. The
// empty repo in tree keeps install scripts that set up Git away from any
// repo further up.
func checkout(root, commit, tree, index string) error {
	defer os.Remove(index)
	for _, c := range []struct {
		dir  string
		args []string
	}{
		{tree, []string{"init", "-q"}},
		{root, []string{"read-tree", "--end-of-options", commit}},
		{root, []string{"checkout-index", "-a", "-q", "--prefix=" + tree + string(filepath.Separator)}},
	} {
		cmd := exec.Command("git", c.args...)
		cmd.Dir = c.dir
		cmd.Env = os.Environ()
		if c.dir == root {
			cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return errors.New(cmp.Or(strings.TrimSpace(stderr.String()), err.Error()))
		}
	}
	return nil
}

// dropOldTrees removes the trees that no preview used for a while.
func dropOldTrees(all, keep string) {
	list, _ := filepath.Glob(filepath.Join(all, "*", ".ready"))
	for _, f := range list {
		if st, err := os.Stat(f); err == nil && filepath.Dir(f) != keep && time.Since(st.ModTime()) > oldTreeAge {
			_ = os.RemoveAll(filepath.Dir(f))
		}
	}
}

const (
	maxIgnoredFiles = 3000
	maxIgnoredBytes = 2 << 20
)

// copyIgnored gives tree the files that Git ignores but the source may
// need, such as generated code. Env files stay out, and links to them from
// earlier versions are removed.
func copyIgnored(root, tree string) {
	cmd := exec.Command("git", "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return
	}
	left := maxIgnoredFiles
	add := func(p string) {
		r, err := filepath.Rel(root, p)
		if err != nil || left <= 0 {
			return
		}
		to := filepath.Join(tree, r)
		if strings.HasPrefix(filepath.Base(p), ".env") {
			if st, err := os.Lstat(to); err == nil && st.Mode()&os.ModeSymlink != 0 {
				_ = os.Remove(to)
			}
			return
		}
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() || st.Size() > maxIgnoredBytes || !ignoredSource[strings.ToLower(filepath.Ext(p))] {
			return
		}
		left--
		if was, err := os.Stat(to); err == nil && was.Size() == st.Size() && was.ModTime().Equal(st.ModTime()) {
			return
		}
		if b, err := os.ReadFile(p); err == nil && os.MkdirAll(filepath.Dir(to), 0o755) == nil && os.WriteFile(to, b, 0o600) == nil {
			_ = os.Chtimes(to, st.ModTime(), st.ModTime())
		}
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(p))
		if !strings.HasSuffix(p, "/") {
			add(full)
			continue
		}
		_ = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
			if err != nil || left <= 0 {
				return filepath.SkipDir
			}
			if !d.IsDir() {
				add(p)
				return nil
			}
			if n := d.Name(); skipDirs[n] || ignoredOutput[n] || strings.HasPrefix(n, ".") {
				return filepath.SkipDir
			}
			return nil
		})
	}
}

var ignoredSource = map[string]bool{
	".vue": true, ".svelte": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".mts": true, ".cjs": true,
	".css": true, ".scss": true, ".sass": true, ".less": true, ".pcss": true, ".json": true, ".svg": true,
}

var ignoredOutput = map[string]bool{"coverage": true, "Pods": true, "vendor": true, "bin": true, "target": true, "playwright-report": true, "test-results": true, "storybook-static": true}

// tooling are packages that never reach a page.
var tooling = regexp.MustCompile(`^(@types/|@?eslint|@typescript-eslint/|typescript-eslint$|typescript$|vue-tsc$|prettier|@prettier/|@?vitest|@?jest|ts-jest$|babel-jest$|@?playwright|@testing-library/|@?cypress|` +
	`@?commitlint|commitizen$|husky$|lint-staged$|simple-git-hooks$|lefthook$|turbo$|nx$|@nx/|lerna$|@changesets/|@?storybook|stylelint|tsx$|ts-node$|rimraf$|concurrently$|npm-run-all|knip$|syncpack$|semantic-release$|@semantic-release/)`)

// builders are packages that shape every page, whether or not a component
// imports them.
var builders = regexp.MustCompile(`^(vite$|vite-|nuxt$|vue$|react$|react-dom$|react-native$|react-native-web$|tailwindcss$|postcss$|autoprefixer$|sass$|sass-embedded$|less$|unocss$|@vitejs/|@tailwindcss/|@nuxt/|@nuxtjs/|unplugin-|@unocss/)`)

// Side is one version of a component: its repo, app and file.
type Side struct {
	Root string
	App  App
	File string
	// Setup is the app's preview setup file, written for the checkout SetupHome.
	Setup     string
	SetupHome string
}

type sideDeps struct {
	side     Side
	versions *Versions
	patches  map[string]string
	// from has a file that uses each package.
	from map[string]string
}

func (s Side) read() *sideDeps {
	s.Root = filepath.Clean(s.Root)
	d := &sideDeps{side: s, versions: ReadVersions(s.Root, s.App.Dir), patches: map[string]string{}, from: map[string]string{}}
	for _, p := range ReadPatches(s.Root) {
		b, _ := os.ReadFile(p.File)
		d.patches[p.Package] += Hash(string(b))
	}
	at := filepath.Join(s.App.Dir, "package.json")
	declared := dependencies(s.App.Dir, s.Root)
	m := ReadModules(s.Root, s.App.Dir)
	exact := s.App.Kind != "nuxt"
	files := []string{filepath.Join(s.Root, filepath.FromSlash(s.File))}
	if s.App.Kind == Native {
		if e := NativeEntry(s.App.Dir); e != "" {
			files = append(files, e)
		}
	}
	if s.App.ConfigFile != "" {
		files = append(files, s.App.ConfigFile)
	}
	if b, err := os.ReadFile(s.Setup); err == nil {
		for _, im := range readImports(string(b)).imports {
			spec := im.spec
			if r, ok := strings.CutPrefix(spec, s.SetupHome+"/"); ok && s.SetupHome != "" {
				spec = filepath.Join(s.Root, r)
			}
			if to, external := m.Resolve(spec, at); external {
				d.from[PackageOf(spec)] = at
			} else if to != "" {
				files = append(files, to)
			}
		}
	} else if s.App.Kind != Native {
		exact = false
	}
	uses := m.Follow(files, nil)
	for spec := range uses.Specs {
		pkg := PackageOf(spec)
		if strings.HasPrefix(spec, "node:") || strings.HasPrefix(spec, "virtual:") {
			continue
		}
		d.from[pkg] = uses.From[pkg]
		if (strings.HasPrefix(spec, "@/") || strings.HasPrefix(spec, "~")) && !d.declares(pkg) {
			// A path alias that only the build tool knows hides what's behind it.
			exact = false
		}
	}
	css := ""
	if s.App.Kind == "vite" {
		if f := FindGlobalCSS(s.App.Dir); f != "" {
			b, _ := os.ReadFile(f)
			css = string(b)
		}
	}
	for name := range declared {
		if d.from[name] == "" && !tooling.MatchString(name) && (!exact || builders.MatchString(name) || strings.Contains(css, name)) {
			d.from[name] = at
		}
	}
	if !exact {
		d.addLocal(m, declared, map[string]bool{})
	}
	return d
}

// addLocal adds what the repo's own packages need, for those the app uses.
func (d *sideDeps) addLocal(m *Modules, names, seen map[string]bool) {
	for name := range names {
		p, ok := m.Packages[name]
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		own := dependencies(p.Dir, p.Dir)
		for n := range own {
			if d.from[n] == "" && !tooling.MatchString(n) {
				d.from[n] = filepath.Join(p.Dir, "package.json")
			}
		}
		d.addLocal(m, own, seen)
	}
}

// asks reports whether a package.json that covers the file names pkg.
func (d *sideDeps) asks(pkg, file string) bool {
	return dependencies(filepath.Dir(file), d.side.Root)[pkg]
}

func (d *sideDeps) declares(pkg string) bool { return d.from[pkg] != "" && d.asks(pkg, d.from[pkg]) }

// in is the same file in another version of the repo.
func (d *sideDeps) in(to *sideDeps, file string) string {
	if r, err := filepath.Rel(d.side.Root, file); err == nil && !strings.HasPrefix(r, "..") {
		return filepath.Join(to.side.Root, r)
	}
	return filepath.Join(to.side.App.Dir, "package.json")
}

// differs compares the packages d uses with their versions in other.
func (d *sideDeps) differs(other *sideDeps) map[string][2]string {
	out := map[string][2]string{}
	for name, file := range d.from {
		if !d.declares(name) {
			continue
		}
		there := d.in(other, file)
		mine, theirs := d.versions.Of(name, file), ""
		if other.asks(name, there) {
			theirs = other.versions.Of(name, there)
			if mine == "" || theirs == "" || mine == theirs && d.patches[name] == other.patches[name] {
				continue
			}
		} else if mine == "" {
			continue
		}
		out[name] = [2]string{mine, theirs}
	}
	return out
}

// DependencyChanges lists the packages that old uses in another version
// than now has, or that now doesn't have at all.
func DependencyChanges(old, now Side) []DepChange {
	a, b := old.read(), now.read()
	out := []DepChange{}
	for name, v := range a.differs(b) {
		out = append(out, DepChange{Name: name, From: v[0], To: v[1]})
	}
	slices.SortFunc(out, func(a, b DepChange) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

var exactVersion = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// StaleInstall returns how to update the packages of now when the change
// needs some that aren't installed, or are in another version.
func StaleInstall(old, now Side) *Install {
	a, b := old.read(), now.read()
	in := InstallFor(b.side.Root, now.App)
	if was, err := os.ReadFile(in.stamp()); err == nil && string(was) == lockHash(in.lock) {
		return nil
	}
	for name, v := range b.differs(a) {
		at := packageDir(filepath.Dir(b.from[name]), b.side.Root, name)
		if !exactVersion.MatchString(v[0]) || at != "" && installedVersion(at) == v[0] {
			continue
		}
		in.Outdated = true
		return in
	}
	return nil
}

func installedVersion(dir string) string {
	var pkg struct {
		Version string `json:"version"`
	}
	_ = readJSONC(filepath.Join(dir, "package.json"), &pkg)
	return pkg.Version
}
