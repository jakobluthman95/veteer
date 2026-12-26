package preview

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// Modules knows how a repo's source files find each other: path aliases
// from tsconfig and Babel, and local packages of any kind of workspace.
type Modules struct {
	Root string `json:"root"`
	// Paths are the aliases: a name or a prefix ending in *, and the
	// absolute paths it may stand for.
	Paths []Alias `json:"paths"`
	// Bases are folders that plain names are looked up in (baseUrl).
	Bases []string `json:"bases"`
	// Packages are the repo's own packages by name.
	Packages map[string]LocalPackage `json:"packages"`
	// Exts are the file endings tried, in order.
	Exts []string `json:"exts"`

	mu    sync.Mutex
	files map[string]*moduleFile
}

// Alias is one path alias.
type Alias struct {
	Name string   `json:"name"`
	To   []string `json:"to"`
}

// LocalPackage is a package whose source is in the repo.
type LocalPackage struct {
	Dir   string `json:"dir"`
	Entry string `json:"entry"`
}

type moduleFile struct {
	imports []moduleImport
}

type moduleImport struct {
	spec  string
	names []string
}

// NativeExts prefers a phone's version of a file to the plain one.
var NativeExts = nativeExts()

func nativeExts() []string {
	var out []string
	for _, platform := range []string{".ios", ".native", "", ".android", ".web"} {
		for _, e := range []string{".tsx", ".ts", ".jsx", ".js"} {
			out = append(out, platform+e)
		}
	}
	return append(out, ".mjs", ".cjs", ".json")
}

var jsonNoise = regexp.MustCompile(`"(?:\\.|[^"\\])*"|//[^\n]*|/\*(?s:.*?)\*/|,\s*([}\]])`)

// readJSONC reads JSON that may have comments and trailing commas.
func readJSONC(path string, out any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if json.Unmarshal(b, out) == nil {
		return nil
	}
	clean := func(s string) string {
		return jsonNoise.ReplaceAllStringFunc(s, func(m string) string {
			switch m[0] {
			case '"':
				return m
			case '/':
				return ""
			}
			return m[len(m)-1:]
		})
	}
	return json.Unmarshal([]byte(clean(clean(string(b)))), out)
}

// ReadModules reads how the source of the app in dir finds its files.
func ReadModules(root, dir string) *Modules {
	m := &Modules{Root: filepath.Clean(root), Packages: map[string]LocalPackage{}, Exts: NativeExts, files: map[string]*moduleFile{}}
	seen := map[string]bool{}
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		for _, n := range []string{"tsconfig.json", "tsconfig.base.json", "jsconfig.json"} {
			m.readTSConfig(filepath.Join(d, n), seen, 0)
		}
		for _, n := range []string{"babel.config.js", "babel.config.json", "babel.config.cjs", ".babelrc", ".babelrc.js"} {
			m.readBabel(filepath.Join(d, n))
		}
		if d == m.Root || !strings.HasPrefix(d, m.Root) || d == filepath.Dir(d) {
			break
		}
	}
	sort.SliceStable(m.Paths, func(i, j int) bool {
		a, b := m.Paths[i].Name, m.Paths[j].Name
		return len(a) > len(b) || len(a) == len(b) && a < b
	})
	m.readPackages()
	return m
}

func (m *Modules) readTSConfig(file string, seen map[string]bool, depth int) {
	if seen[file] || depth > 6 {
		return
	}
	seen[file] = true
	var c struct {
		Extends any `json:"extends"`
		Options struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if readJSONC(file, &c) != nil {
		return
	}
	base := filepath.Dir(file)
	if c.Options.BaseURL != "" {
		base = filepath.Join(base, c.Options.BaseURL)
		m.addBase(base)
	}
	for name, to := range c.Options.Paths {
		if name == "*" {
			for _, t := range to {
				m.addBase(filepath.Join(base, strings.TrimSuffix(t, "*")))
			}
			continue
		}
		var abs []string
		for _, t := range to {
			abs = append(abs, filepath.Join(base, t))
		}
		m.addAlias(name, abs)
	}
	var parents []string
	switch e := c.Extends.(type) {
	case string:
		parents = []string{e}
	case []any:
		for _, p := range e {
			if s, ok := p.(string); ok {
				parents = append(parents, s)
			}
		}
	}
	for _, p := range parents {
		if !strings.HasPrefix(p, ".") {
			continue
		}
		p = filepath.Join(filepath.Dir(file), p)
		if filepath.Ext(p) != ".json" {
			p += ".json"
		}
		m.readTSConfig(p, seen, depth+1)
	}
}

func (m *Modules) addBase(dir string) {
	dir = filepath.Clean(dir)
	for _, b := range m.Bases {
		if b == dir {
			return
		}
	}
	m.Bases = append(m.Bases, dir)
}

func (m *Modules) addAlias(name string, to []string) {
	for _, a := range m.Paths {
		if a.Name == name {
			return
		}
	}
	m.Paths = append(m.Paths, Alias{Name: name, To: to})
}

var (
	babelAlias = regexp.MustCompile(`(?s)["']?alias["']?\s*:\s*\{([^}]*)\}`)
	babelPair  = regexp.MustCompile(`["']?([@~#\w][\w@~#./-]*)["']?\s*:\s*["'](\.[^"']*)["']`)
)

// readBabel reads the aliases of babel-plugin-module-resolver.
func (m *Modules) readBabel(file string) {
	b, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(b), "module-resolver") {
		return
	}
	for _, block := range babelAlias.FindAllStringSubmatch(string(b), -1) {
		for _, p := range babelPair.FindAllStringSubmatch(block[1], -1) {
			to := filepath.Join(filepath.Dir(file), p[2])
			m.addAlias(p[1], []string{to})
			m.addAlias(p[1]+"/*", []string{filepath.Join(to, "*")})
		}
	}
}

// readPackages finds every named package in the repo, whatever tool ties
// them together: npm, pnpm, Yarn and Bun workspaces, Lerna, Nx or Turborepo.
func (m *Modules) readPackages() {
	_ = filepath.WalkDir(m.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			depth := strings.Count(strings.TrimPrefix(p, m.Root), string(filepath.Separator))
			if p != m.Root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") || d.Name() == "ios" || d.Name() == "android" || depth > 6) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "package.json" || filepath.Dir(p) == m.Root {
			return nil
		}
		var pkg struct {
			Name   string `json:"name"`
			Source string `json:"source"`
			Native string `json:"react-native"`
			Module string `json:"module"`
			Main   string `json:"main"`
		}
		if readJSONC(p, &pkg) != nil || pkg.Name == "" {
			return nil
		}
		dir := filepath.Dir(p)
		for _, e := range []string{pkg.Source, pkg.Native, "src/index", "index", pkg.Module, pkg.Main} {
			if e == "" {
				continue
			}
			if f := m.file(filepath.Join(dir, e)); f != "" {
				m.Packages[pkg.Name] = LocalPackage{Dir: dir, Entry: f}
				return nil
			}
		}
		m.Packages[pkg.Name] = LocalPackage{Dir: dir}
		return nil
	})
}

// file finds the source file a path without its ending stands for.
func (m *Modules) file(p string) string {
	if fileExists(p) {
		return p
	}
	for _, e := range m.Exts {
		if fileExists(p + e) {
			return p + e
		}
	}
	for _, e := range m.Exts {
		if f := filepath.Join(p, "index"+e); fileExists(f) {
			return f
		}
	}
	return ""
}

// Resolve finds the file in the repo that spec means in from. For a package
// from a registry it returns "" and true.
func (m *Modules) Resolve(spec, from string) (file string, external bool) {
	if strings.HasPrefix(spec, ".") {
		return m.file(filepath.Join(filepath.Dir(from), spec)), false
	}
	if filepath.IsAbs(spec) {
		return m.file(spec), false
	}
	for _, a := range m.Paths {
		rest, ok := "", a.Name == spec
		if prefix, star := strings.CutSuffix(a.Name, "*"); star {
			rest, ok = strings.CutPrefix(spec, prefix)
		}
		if !ok {
			continue
		}
		for _, to := range a.To {
			if f := m.file(strings.Replace(to, "*", rest, 1)); f != "" {
				return f, false
			}
		}
	}
	name := PackageOf(spec)
	if p, ok := m.Packages[name]; ok {
		if spec == name {
			return p.Entry, false
		}
		sub := strings.TrimPrefix(spec, name+"/")
		for _, base := range []string{p.Dir, filepath.Join(p.Dir, "src")} {
			if f := m.file(filepath.Join(base, sub)); f != "" {
				return f, false
			}
		}
	}
	for _, b := range m.Bases {
		if f := m.file(filepath.Join(b, spec)); f != "" && !strings.Contains(f, "node_modules") {
			return f, false
		}
	}
	return "", true
}

// PackageOf is the package an import comes from: "a/b" is from "a".
func PackageOf(spec string) string {
	parts := strings.SplitN(spec, "/", 3)
	if strings.HasPrefix(spec, "@") && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

var (
	importFrom   = regexp.MustCompile(`(?m)^[ \t]*(?:import|export)\s+(type\s)?\s*([\w*{}\s,$]*?)\s*from\s*["']([^"'\n]+)["']`)
	importBare   = regexp.MustCompile(`(?m)^[ \t]*import\s*["']([^"'\n]+)["']`)
	importCall   = regexp.MustCompile(`\b(?:require|import)\(\s*["']([^"'\n]+)["']\s*\)`)
	importNames  = regexp.MustCompile(`\{([^}]*)\}`)
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
)

func readImports(src string) *moduleFile {
	src = blockComment.ReplaceAllString(src, "")
	f := &moduleFile{}
	for _, m := range importFrom.FindAllStringSubmatch(src, -1) {
		if m[1] != "" {
			continue
		}
		im := moduleImport{spec: m[3]}
		onlyTypes := false
		if n := importNames.FindStringSubmatch(m[2]); n != nil {
			onlyTypes = strings.HasPrefix(strings.TrimSpace(m[2]), "{")
			for _, part := range strings.Split(n[1], ",") {
				part = strings.TrimSpace(part)
				if part == "" || strings.HasPrefix(part, "type ") {
					continue
				}
				onlyTypes = false
				im.names = append(im.names, strings.Fields(part)[0])
			}
		}
		if !onlyTypes {
			f.imports = append(f.imports, im)
		}
	}
	for _, re := range []*regexp.Regexp{importBare, importCall} {
		for _, m := range re.FindAllStringSubmatch(src, -1) {
			f.imports = append(f.imports, moduleImport{spec: m[1]})
		}
	}
	return f
}

func (m *Modules) read(file string) *moduleFile {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f, ok := m.files[file]; ok {
		return f
	}
	f := &moduleFile{}
	if b, err := os.ReadFile(file); err == nil {
		f = readImports(string(b))
	}
	m.files[file] = f
	return f
}

// Uses is what a set of files needs, followed through the repo's source.
type Uses struct {
	// Specs are the imports from registry packages, with the names taken
	// from each, and From a file that imports each package.
	Specs map[string][]string
	From  map[string]string
	// Files is how many source files were read.
	Files int
}

var sourceExt = map[string]bool{".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mjs": true, ".cjs": true, ".vue": true, ".svelte": true}

// Follow reads the imports of files and of every local file they lead to.
// It stops early when stop returns true for an import.
func (m *Modules) Follow(files []string, stop func(spec string) bool) *Uses {
	u := &Uses{Specs: map[string][]string{}, From: map[string]string{}}
	names := map[string]map[string]bool{}
	seen := map[string]bool{}
	queue := append([]string{}, files...)
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		if seen[file] {
			continue
		}
		seen[file] = true
		f := m.read(file)
		for _, im := range f.imports {
			to, external := m.Resolve(im.spec, file)
			if external {
				if names[im.spec] == nil {
					names[im.spec] = map[string]bool{}
				}
				for _, n := range im.names {
					names[im.spec][n] = true
				}
				if pkg := PackageOf(im.spec); u.From[pkg] == "" {
					u.From[pkg] = file
				}
				if stop != nil && stop(im.spec) {
					u.Files = len(seen)
					return u
				}
				continue
			}
			if to != "" && sourceExt[filepath.Ext(to)] {
				queue = append(queue, to)
			}
		}
	}
	for spec, set := range names {
		list := make([]string, 0, len(set))
		for n := range set {
			list = append(list, n)
		}
		sort.Strings(list)
		u.Specs[spec] = list
	}
	u.Files = len(seen)
	return u
}
