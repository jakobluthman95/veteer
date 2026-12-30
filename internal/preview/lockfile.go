package preview

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Versions knows which version of each package a project uses: the one its
// lock file has, or else the range its package.json asks for.
type Versions struct {
	root string
	// byImporter has the direct packages of each folder (pnpm).
	byImporter map[string]map[string]string
	// byName has the version a package name resolves to for most of the
	// project, and byRange the one for a name and range (Yarn).
	byName  map[string]string
	byRange map[string]string
	ranges  map[string]map[string]string
}

// ReadVersions reads the lock file that covers dir.
func ReadVersions(root, dir string) *Versions {
	v := &Versions{root: filepath.Clean(root), byImporter: map[string]map[string]string{}, byName: map[string]string{}, byRange: map[string]string{}, ranges: map[string]map[string]string{}}
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if v.readLock(d) || d == v.root || !strings.HasPrefix(d, v.root) || d == filepath.Dir(d) {
			return v
		}
	}
}

func (v *Versions) readLock(dir string) bool {
	if b, err := os.ReadFile(filepath.Join(dir, "pnpm-lock.yaml")); err == nil {
		v.readPnpm(dir, string(b))
		return true
	}
	for _, n := range []string{"package-lock.json", "npm-shrinkwrap.json"} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err == nil {
			v.readNpm(dir, b)
			return true
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "yarn.lock")); err == nil {
		v.readYarn(string(b))
		return true
	}
	if fileExists(filepath.Join(dir, "bun.lock")) {
		v.readBun(filepath.Join(dir, "bun.lock"))
		return true
	}
	return false
}

func (v *Versions) readPnpm(dir, text string) {
	if i := strings.Index(text, "\npackages:"); i > 0 {
		text = text[:i]
	}
	type dep struct {
		Version string `yaml:"version"`
	}
	type importer struct {
		Dependencies map[string]yaml.Node `yaml:"dependencies"`
		Dev          map[string]yaml.Node `yaml:"devDependencies"`
		Optional     map[string]yaml.Node `yaml:"optionalDependencies"`
	}
	var lock struct {
		Importers map[string]importer `yaml:"importers"`
		importer  `yaml:",inline"`
	}
	if yaml.Unmarshal([]byte(text), &lock) != nil {
		return
	}
	if lock.Importers == nil {
		lock.Importers = map[string]importer{".": lock.importer}
	}
	for at, im := range lock.Importers {
		set := map[string]string{}
		for _, deps := range []map[string]yaml.Node{im.Dev, im.Optional, im.Dependencies} {
			for name, n := range deps {
				version := n.Value
				var d dep
				if n.Kind == yaml.MappingNode && n.Decode(&d) == nil {
					version = d.Version
				}
				version, _, _ = strings.Cut(version, "(")
				if version == "" || strings.HasPrefix(version, "link:") || strings.HasPrefix(version, "file:") {
					continue
				}
				if i := strings.LastIndex(version, "@"); i > 0 && !strings.Contains(version, "://") {
					version = "npm:" + version
				}
				set[name] = version
				if at == "." || v.byName[name] == "" {
					v.byName[name] = version
				}
			}
		}
		v.byImporter[filepath.Join(dir, filepath.FromSlash(at))] = set
	}
}

func (v *Versions) readNpm(dir string, b []byte) {
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
			Link    bool   `json:"link"`
		} `json:"packages"`
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}
	if json.Unmarshal(b, &lock) != nil {
		return
	}
	for name, d := range lock.Dependencies {
		v.byName[name] = d.Version
	}
	for at, p := range lock.Packages {
		i := strings.LastIndex(at, "node_modules/")
		if i < 0 || p.Link || p.Version == "" {
			continue
		}
		name := at[i+len("node_modules/"):]
		if owner := strings.TrimSuffix(at[:i], "/"); owner == "" {
			v.byName[name] = p.Version
		} else if !strings.Contains(owner, "node_modules") {
			d := filepath.Join(dir, filepath.FromSlash(owner))
			if v.byImporter[d] == nil {
				v.byImporter[d] = map[string]string{}
			}
			v.byImporter[d][name] = p.Version
		}
	}
}

var (
	yarnEntry   = regexp.MustCompile(`(?m)^("?[^\s#"][^\n]*?):\n((?:[ \t]+[^\n]*\n?)+)`)
	yarnVersion = regexp.MustCompile(`(?m)^\s+version:?\s+"?([^"\s]+)"?`)
)

func (v *Versions) readYarn(text string) {
	for _, m := range yarnEntry.FindAllStringSubmatch(text, -1) {
		version := yarnVersion.FindStringSubmatch(m[2])
		if version == nil {
			continue
		}
		for _, key := range strings.Split(strings.ReplaceAll(m[1], `"`, ""), ",") {
			key = strings.TrimSpace(key)
			i := strings.Index(key[min(1, len(key)):], "@") + 1
			if i <= 0 {
				continue
			}
			name, want := key[:i], strings.TrimPrefix(key[i+1:], "npm:")
			if strings.HasPrefix(want, "workspace:") || version[1] == "0.0.0-use.local" {
				continue
			}
			v.byRange[name+"@"+want] = version[1]
			if newerVersion(version[1], v.byName[name]) {
				v.byName[name] = version[1]
			}
		}
	}
}

func (v *Versions) readBun(file string) {
	var lock struct {
		Packages map[string][]any `json:"packages"`
	}
	if readJSONC(file, &lock) != nil {
		return
	}
	for name, p := range lock.Packages {
		if len(p) == 0 {
			continue
		}
		id, _ := p[0].(string)
		if version, ok := strings.CutPrefix(id, name+"@"); ok && !strings.HasPrefix(version, "workspace:") {
			v.byName[name] = version
		}
	}
}

func (v *Versions) rangesAt(dir string) map[string]string {
	if r, ok := v.ranges[dir]; ok {
		return r
	}
	var p struct {
		Dependencies map[string]string `json:"dependencies"`
		Dev          map[string]string `json:"devDependencies"`
		Peer         map[string]string `json:"peerDependencies"`
	}
	out := map[string]string{}
	if readJSONC(filepath.Join(dir, "package.json"), &p) == nil {
		for _, m := range []map[string]string{p.Peer, p.Dev, p.Dependencies} {
			for k, r := range m {
				out[k] = r
			}
		}
	}
	v.ranges[dir] = out
	return out
}

// Of is the version of a package that the file from uses, or "" when
// nothing in the project asks for it.
func (v *Versions) Of(name, from string) string {
	want := ""
	for d := filepath.Dir(from); ; d = filepath.Dir(d) {
		if got := v.byImporter[d][name]; got != "" {
			return got
		}
		if r := v.rangesAt(d)[name]; r != "" && (want == "" || want == "*") {
			want = r
		}
		if d == v.root || !strings.HasPrefix(d, v.root) || d == filepath.Dir(d) {
			break
		}
	}
	if got := v.byRange[name+"@"+want]; got != "" {
		return got
	}
	if got := v.byName[name]; got != "" {
		return got
	}
	for _, p := range []string{"workspace:", "link:", "file:", "portal:", "catalog:"} {
		if strings.HasPrefix(want, p) {
			return ""
		}
	}
	if rest, ok := strings.CutPrefix(want, "patch:"); ok {
		rest, _, _ = strings.Cut(rest, "#")
		if u, err := url.QueryUnescape(rest); err == nil {
			rest = u
		}
		if i := strings.LastIndex(rest, "@"); i > 0 {
			return strings.TrimPrefix(rest[i+1:], "npm:")
		}
		return ""
	}
	return want
}

// Patch is a change the project makes to an installed package.
type Patch struct {
	Package string
	Version string
	File    string
}

// ReadPatches finds the patches of pnpm, Bun and patch-package.
func ReadPatches(root string) []Patch {
	var out []Patch
	seen := map[string]bool{}
	add := func(id, file string) {
		if seen[id] || !fileExists(file) {
			return
		}
		seen[id] = true
		name, version := id, ""
		if i := strings.LastIndex(id, "@"); i > 0 {
			name, version = id[:i], id[i+1:]
		}
		out = append(out, Patch{Package: name, Version: version, File: file})
	}
	var pkg struct {
		Patched map[string]string `json:"patchedDependencies"`
		Pnpm    struct {
			Patched map[string]string `json:"patchedDependencies"`
		} `json:"pnpm"`
	}
	_ = readJSONC(filepath.Join(root, "package.json"), &pkg)
	var ws struct {
		Patched map[string]string `yaml:"patchedDependencies"`
	}
	if b, err := os.ReadFile(filepath.Join(root, "pnpm-workspace.yaml")); err == nil {
		_ = yaml.Unmarshal(b, &ws)
	}
	for _, m := range []map[string]string{pkg.Patched, pkg.Pnpm.Patched, ws.Patched} {
		for id, f := range m {
			add(id, filepath.Join(root, filepath.FromSlash(f)))
		}
	}
	files, _ := filepath.Glob(filepath.Join(root, "patches", "*.patch"))
	for _, f := range files {
		parts := strings.Split(strings.TrimSuffix(filepath.Base(f), ".patch"), "+")
		if len(parts) < 2 || strings.Contains(filepath.Base(f), "++") {
			continue
		}
		version := parts[len(parts)-1]
		name := parts[0]
		if strings.HasPrefix(name, "@") && len(parts) > 2 {
			name += "/" + parts[1]
		}
		add(name+"@"+version, f)
	}
	return out
}
