package preview

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Native is the kind of a React Native app. Its components are drawn as
// web elements by react-native-web, with tools Dogumentor keeps itself.
const Native = "native"

var nativeMarks = []string{"metro.config.js", "metro.config.cjs", "metro.config.ts", "app.config.js", "app.config.ts", "react-native.config.js", "eas.json"}

// ownDeps are the packages one package.json asks for.
func ownDeps(dir string) map[string]bool { return dependencies(dir, dir) }

// nativeAppAt reports whether dir holds a React Native app: something in it
// builds one, and React Native is among its packages or the repo's.
func nativeAppAt(dir, root string) bool {
	if !fileExists(filepath.Join(dir, "package.json")) {
		return false
	}
	built := false
	for _, n := range nativeMarks {
		built = built || fileExists(filepath.Join(dir, n))
	}
	if !built {
		android, _ := os.Stat(filepath.Join(dir, "android"))
		ios, _ := os.Stat(filepath.Join(dir, "ios"))
		built = android != nil && android.IsDir() || ios != nil && ios.IsDir()
	}
	if !built && fileExists(filepath.Join(dir, "app.json")) {
		built = ownDeps(dir)["expo"] || ownDeps(dir)["react-native"]
	}
	if !built {
		return false
	}
	deps := dependencies(dir, root)
	return deps["react-native"] || deps["expo"]
}

func nativeApp(dir string) App { return App{Dir: dir, Kind: Native, Framework: "react"} }

func findNativeApps(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if p != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") || strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator)) > 4) {
			return filepath.SkipDir
		}
		if nativeAppAt(p, root) {
			out = append(out, p)
			return filepath.SkipDir
		}
		return nil
	})
	return out
}

// detectNative finds the React Native app for a component outside any app's
// folder: one that depends on the component's package, or the first one. A
// repo with only a component library is its own app.
func detectNative(root, abs string) (App, bool) {
	if ext := strings.ToLower(filepath.Ext(abs)); ext != ".tsx" && ext != ".jsx" {
		return App{}, false
	}
	pkg := packageName(root, filepath.Dir(abs))
	apps := findNativeApps(root)
	for _, a := range apps {
		if pkg != "" && ownDeps(a)[pkg] {
			return nativeApp(a), true
		}
	}
	if len(apps) > 0 {
		return nativeApp(apps[0]), true
	}
	for dir := filepath.Dir(abs); strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
		if fileExists(filepath.Join(dir, "package.json")) && ownDeps(dir)["react-native"] {
			return nativeApp(dir), true
		}
		if dir == root {
			break
		}
	}
	return App{}, false
}

func isReactNative(spec string) bool {
	return spec == "react-native" || strings.HasPrefix(spec, "react-native/")
}

// usesNative reports whether a component is built with React Native,
// itself or through the local components it uses.
func usesNative(root, abs string) bool {
	if !dependsOnNative(root, filepath.Dir(abs)) {
		return false
	}
	found := false
	ReadModules(root, filepath.Dir(abs)).Follow([]string{abs}, func(spec string) bool {
		found = found || isReactNative(spec)
		return found
	})
	return found
}

func dependsOnNative(root, dir string) bool { return dependencies(dir, root)["react-native"] }

// Kit is the folder, outside every repo, with what a React Native app's
// previews are built with: the tools, and the app's packages at the
// versions its lock file has.
type Kit struct {
	Dir string `json:"dir"`
	// Specs are the packages the app's source imports, with the names it
	// takes from each, for the stand-ins.
	Specs   map[string][]string `json:"specs"`
	Modules *Modules            `json:"modules"`
	// StandIns are the packages that are never loaded, only replaced.
	StandIns []string `json:"standIns"`
	// Newer are packages the project has installed in another version than
	// its lock file says, so the kit's are used.
	Newer []string `json:"newer,omitempty"`
	// Fonts are the repo's font files.
	Fonts []string `json:"fonts"`
	// Entry is the file the app starts from.
	Entry string `json:"entry"`
	// SVG: the app's build turns .svg files into components.
	SVG bool `json:"svg"`

	manifest []byte
	patches  []Patch
	count    int
}

// phoneOnly are packages that only wrap a phone's own features, so there's
// nothing in them to download for a preview.
var phoneOnly = regexp.MustCompile(`^(@react-native-firebase/|@braze/|@notifee/|@sentry/react-native$|@shopify/react-native-skia$|@env$|victory-native$|` +
	`rive-react-native$|lottie-react-native$|mixpanel-react-native$|opentok-react-native$|agora-react-native-|@react-native-community/geolocation$|@stripe/stripe-react-native$|` +
	`react-native-(config|agora|webview|video|maps|callkeep|voip-push-notification|keychain|biometrics|permissions|adjust|bootsplash|splash-screen|image-picker|` +
	`document-picker|in-app-review|inappbrowser-reborn|restart|share|exit-app|launch-arguments|vision-camera|camera|ble-plx|iap|purchases|fs|blob-util|sound|` +
	`haptic-feedback|haptic-patterns|push-notification|onesignal|fbsdk-next|contacts|calendar-events|nfc-manager|health|track-player|code-push|edge-to-edge)$)`)

// StandIn reports whether a package is replaced instead of installed.
func StandIn(pkg string) bool { return phoneOnly.MatchString(pkg) }

var kitTools = map[string]string{
	"esbuild": "^0.25.0", "@babel/core": "^7.26.0", "@babel/plugin-transform-flow-strip-types": "^7.26.0", "rolldown": "^1.0.0",
	"react-native-web-linear-gradient": "^1.1.2",
}

const kitNode = "^20.19.0 || >=22.12.0"

const kitCommand = "npm install --ignore-scripts --legacy-peer-deps --no-audit --no-fund"

var plainVersion = regexp.MustCompile(`^[~^<>=v]*\d[\w.+-]*$|^npm:|^https?://|^git|^github:`)

// NativeKit works out what previews of the app need, following the imports
// of the app and of file.
func NativeKit(root string, app App, file string) *Kit {
	root = filepath.Clean(root)
	k := &Kit{Modules: ReadModules(root, app.Dir)}
	from := []string{filepath.Join(root, filepath.FromSlash(file))}
	if k.Entry = NativeEntry(app.Dir); k.Entry != "" {
		from = append(from, k.Entry)
	}
	k.Fonts = findFonts(root, app.Dir)
	deps := dependencies(app.Dir, root)
	k.SVG = deps["react-native-svg-transformer"] || deps["@svgr/core"] || deps["@svgr/webpack"]
	uses := k.Modules.Follow(from, nil)
	k.Specs = uses.Specs

	versions := ReadVersions(root, app.Dir)
	at := filepath.Join(app.Dir, "package.json")
	react := versions.Of("react", at)
	if !plainVersion.MatchString(react) {
		react = "^19.0.0"
	}
	tools := map[string]string{"react": react, "react-dom": react, "react-native-web": "^0.21.0"}
	if m := major(strings.TrimLeft(react, "~^<>=v ")); m == 16 || m == 17 {
		tools["react-native-web"] = "^0.18.12"
	}
	for n, v := range kitTools {
		tools[n] = v
	}
	wanted := map[string]string{}
	for spec := range uses.Specs {
		pkg := PackageOf(spec)
		if StandIn(pkg) {
			if !slices.Contains(k.StandIns, pkg) {
				k.StandIns = append(k.StandIns, pkg)
			}
			continue
		}
		if tools[pkg] != "" || isReactNative(pkg) || strings.HasPrefix(pkg, "@types/") || strings.HasPrefix(pkg, "node:") {
			continue
		}
		importer := uses.From[pkg]
		if at := packageDir(filepath.Dir(importer), root, pkg); at != "" {
			v := versions.Of(pkg, importer)
			if !exactVersion.MatchString(v) || installedVersion(at) == v {
				continue
			}
			k.Newer = append(k.Newer, pkg)
		}
		if v := versions.Of(pkg, importer); plainVersion.MatchString(v) {
			wanted[pkg] = v
		} else if v := versions.Of(pkg, at); plainVersion.MatchString(v) {
			wanted[pkg] = v
		}
	}
	slices.Sort(k.StandIns)
	slices.Sort(k.Newer)
	for _, extra := range []string{"react-native-safe-area-context", "@react-navigation/native", "react-native-worklets", "react-redux"} {
		if wanted[extra] == "" && packageDir(app.Dir, root, extra) == "" {
			if v := versions.Of(extra, at); plainVersion.MatchString(v) {
				wanted[extra] = v
			}
		}
	}
	for _, p := range ReadPatches(root) {
		if wanted[p.Package] != "" {
			k.patches = append(k.patches, p)
		}
	}
	k.count = len(wanted) + len(tools)
	k.manifest, _ = json.MarshalIndent(map[string]any{
		"name": "dogumentor-preview-kit", "private": true,
		"dependencies":         tools,
		"optionalDependencies": wanted,
		"overrides":            map[string]string{"react": "$react", "react-dom": "$react-dom"},
	}, "", "  ")
	id := string(k.manifest)
	for _, p := range k.patches {
		b, _ := os.ReadFile(p.File)
		id += p.Package + string(b)
	}
	k.Dir = filepath.Join(dir(), Native, Hash(id))
	return k
}

// findFonts lists the font files of a repo, those of the app's own flavors last.
func findFonts(root, app string) []string {
	var shared, flavored []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".") || d.Name() == "Pods") {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".ttf", ".otf", ".woff2":
			if strings.HasPrefix(p, filepath.Join(app, "android")) || strings.HasPrefix(p, filepath.Join(app, "ios")) {
				flavored = append(flavored, p)
			} else {
				shared = append(shared, p)
			}
		}
		return nil
	})
	return append(shared, flavored...)
}

// NativeEntry is the file an app starts from.
func NativeEntry(dir string) string {
	var pkg struct {
		Main string `json:"main"`
	}
	_ = readJSONC(filepath.Join(dir, "package.json"), &pkg)
	m := &Modules{Exts: NativeExts}
	for _, n := range []string{pkg.Main, "index", "src/main", "src/index", "App", "src/App", "app/_layout", "src/app/_layout"} {
		if n == "" {
			continue
		}
		if f := m.file(filepath.Join(dir, n)); f != "" && sourceExt[filepath.Ext(f)] {
			return f
		}
	}
	return ""
}

func (k *Kit) done() string { return filepath.Join(k.Dir, ".installed") }

// Ready reports whether the kit is installed.
func (k *Kit) Ready() bool { return fileExists(k.done()) }

// NeedsKit returns how to install the kit, or nil when it's there.
func (k *Kit) NeedsKit(root string, app App) *Install {
	in := &Install{App: rel(root, app.Dir), Dir: k.Dir, Command: kitCommand, Kit: true, Packages: k.count, app: app, repo: filepath.Clean(root), kit: k}
	last, _ := os.ReadFile(in.stamp())
	if k.Ready() {
		now := time.Now()
		_ = os.Chtimes(k.done(), now, now)
		if string(last) != k.Dir {
			in.mark(k.Dir)
		}
		return nil
	}
	in.Outdated = len(last) > 0
	return in
}

func (k *Kit) prepare() error {
	if err := os.MkdirAll(k.Dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(k.Dir, "package.json"), k.manifest, 0o600)
}

// finish checks the install, applies the project's own patches and removes
// kits that no preview used for a month.
func (k *Kit) finish() bool {
	for _, n := range []string{"esbuild", "rolldown", "react", "react-dom", "react-native-web"} {
		if packageDir(k.Dir, k.Dir, n) == "" {
			return false
		}
	}
	for _, p := range k.patches {
		k.patch(p)
	}
	if os.WriteFile(k.done(), nil, 0o600) != nil {
		return false
	}
	kits, _ := filepath.Glob(filepath.Join(filepath.Dir(k.Dir), "*", ".installed"))
	for _, f := range kits {
		if st, err := os.Stat(f); err == nil && filepath.Dir(f) != k.Dir && time.Since(st.ModTime()) > 30*24*time.Hour {
			_ = os.RemoveAll(filepath.Dir(f))
		}
	}
	return true
}

func (k *Kit) patch(p Patch) {
	target := packageDir(k.Dir, k.Dir, p.Package)
	if target == "" {
		return
	}
	var pkg struct {
		Version string `json:"version"`
	}
	if readJSONC(filepath.Join(target, "package.json"), &pkg) != nil || p.Version != "" && pkg.Version != p.Version {
		return
	}
	b, err := os.ReadFile(p.File)
	if err != nil {
		return
	}
	at := target
	if strings.Contains(string(b), "a/node_modules/") {
		at = k.Dir
	}
	cmd := exec.Command("git", "apply", "-p1", "--whitespace=nowarn", p.File)
	cmd.Dir = at
	cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(at), "GIT_DIR="+filepath.Join(k.Dir, ".no-git"))
	_ = cmd.Run()
}
