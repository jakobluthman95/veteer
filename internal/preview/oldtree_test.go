package preview

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=a", "-c", "user.email=a@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func pnpmLock(deps ...string) string {
	out := "lockfileVersion: '9.0'\n\nimporters:\n\n  .:\n    dependencies:\n"
	for _, d := range deps {
		name, version, _ := strings.Cut(d, " ")
		out += "      " + name + ":\n        specifier: ^1.0.0\n        version: " + version + "\n"
	}
	return out
}

// shop is a Vite app whose last commit is the old version. The working tree
// then drops one package, upgrades another and adds a third.
func shop(t *testing.T) (root, base, setup string) {
	root = files(t, map[string]string{
		".gitignore":                  "node_modules\n.env\ngenerated\n",
		"package.json":                `{"dependencies":{"react":"^1.0.0","react-dom":"^1.0.0","icons-a":"^1.0.0","dates":"^1.0.0","unrelated":"^1.0.0"},"devDependencies":{"vite":"^1.0.0","eslint":"^1.0.0"}}`,
		"pnpm-lock.yaml":              pnpmLock("react 1.0.0", "react-dom 1.0.0", "icons-a 1.0.0", "dates 1.0.0", "unrelated 1.0.0", "vite 1.0.0", "eslint 1.0.0"),
		"vite.config.ts":              "import { defineConfig } from 'vite';\nexport default defineConfig({});\n",
		"src/card.tsx":                "import { Star } from 'icons-a';\nimport { format } from './date';\nexport const Card = () => <Star>{format()}</Star>;\n",
		"src/date.ts":                 "import { f } from 'dates';\nexport const format = f;\n",
		"src/other.tsx":               "import { u } from 'unrelated';\nexport const Other = () => <b>{u}</b>;\n",
		".env":                        "KEY=secret\n",
		"src/generated/api.ts":        "export const api = 1;\n",
		"node_modules/x/package.json": "{}",
	})
	setup = filepath.Join(t.TempDir(), "shop.setup.tsx")
	write(t, setup, "export const wrap = (node) => node;\n", 0o600)
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-qm", "one")
	base = gitIn(t, root, "rev-parse", "HEAD")
	write(t, filepath.Join(root, "package.json"), `{"dependencies":{"react":"^1.0.0","react-dom":"^1.0.0","icons-b":"^1.0.0","dates":"^2.0.0","unrelated":"^2.0.0"},"devDependencies":{"vite":"^1.0.0","eslint":"^2.0.0"}}`, 0o644)
	write(t, filepath.Join(root, "pnpm-lock.yaml"), pnpmLock("react 1.0.0", "react-dom 1.0.0", "icons-b 1.0.0", "dates 2.0.0", "unrelated 2.0.0", "vite 1.0.0", "eslint 2.0.0"), 0o644)
	write(t, filepath.Join(root, "src", "card.tsx"), "import { Star } from 'icons-b';\nimport { format } from './date';\nexport const Card = () => <Star>{format()}</Star>;\n", 0o644)
	return root, base, setup
}

func sides(t *testing.T, root, base, setup, file string) (old, now Side) {
	t.Helper()
	tree, err := OldTree(root, base)
	if err != nil {
		t.Fatal(err)
	}
	side := func(r string) Side {
		app, err := DetectApp(r, file)
		if err != nil {
			t.Fatal(err)
		}
		return Side{Root: r, App: app, File: file, Setup: setup, SetupHome: root}
	}
	return side(tree), side(root)
}

func TestOldTree(t *testing.T) {
	root, base, _ := shop(t)
	before := gitIn(t, root, "status", "--porcelain")
	tree, err := OldTree(root, base)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(tree, root) {
		t.Errorf("the old version is inside the repo: %s", tree)
	}
	if b, _ := os.ReadFile(filepath.Join(tree, "src", "card.tsx")); !strings.Contains(string(b), "icons-a") {
		t.Errorf("the old source isn't there: %s", b)
	}
	if !fileExists(filepath.Join(tree, "src", "generated", "api.ts")) {
		t.Error("generated source that Git ignores is missing")
	}
	if _, err := os.Lstat(filepath.Join(tree, ".env")); err == nil {
		t.Error("the project's .env shouldn't be in the old version")
	}
	if fileExists(filepath.Join(tree, "node_modules", "x", "package.json")) {
		t.Error("the new version's packages were copied")
	}
	if after := gitIn(t, root, "status", "--porcelain"); after != before {
		t.Errorf("the repo changed:\n%s\n%s", before, after)
	}
	write(t, filepath.Join(tree, "kept"), "", 0o644)
	if again, err := OldTree(root, base); err != nil || again != tree || !fileExists(filepath.Join(tree, "kept")) {
		t.Errorf("the same commit should reuse its tree: %s %v", again, err)
	}
	if _, err := OldTree(root, "0123456789012345678901234567890123456789"); err == nil {
		t.Error("a missing commit should fail")
	}
}

func TestDependencyChanges(t *testing.T) {
	root, base, setup := shop(t)
	old, now := sides(t, root, base, setup, "src/card.tsx")
	got := DependencyChanges(old, now)
	want := []DepChange{{"dates", "1.0.0", "2.0.0"}, {"icons-a", "1.0.0", ""}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v, want %+v", got, want)
	}

	write(t, filepath.Join(root, "src", "plain.tsx"), "export const Plain = () => <b />;\n", 0o644)
	plain := now
	plain.File = "src/plain.tsx"
	was := old
	was.File = "src/plain.tsx"
	if got := DependencyChanges(was, plain); len(got) != 0 {
		t.Errorf("packages the component doesn't use shouldn't count: %+v", got)
	}

	write(t, setup, "import { Star } from 'icons-a';\nexport const wrap = (node) => <Star>{node}</Star>;\n", 0o600)
	if got := DependencyChanges(was, plain); len(got) != 1 || got[0].Name != "icons-a" {
		t.Errorf("packages the setup file uses should count: %+v", got)
	}

	was.App.Kind, plain.App.Kind = "nuxt", "nuxt"
	names := []string{}
	for _, c := range DependencyChanges(was, plain) {
		names = append(names, c.Name)
	}
	if s := strings.Join(names, " "); s != "dates icons-a unrelated" {
		t.Errorf("Nuxt imports by itself, so every package but tooling counts: %s", s)
	}
}

func TestStaleInstall(t *testing.T) {
	root, base, setup := shop(t)
	old, now := sides(t, root, base, setup, "src/card.tsx")
	have := func(name, version string) {
		write(t, filepath.Join(root, "node_modules", name, "package.json"), `{"version":"`+version+`"}`, 0o644)
	}
	have("icons-b", "1.0.0")
	have("dates", "1.0.0")
	if in := StaleInstall(old, now); in == nil || !in.Outdated || in.Dir != root {
		t.Errorf("an old version of a package is installed: %+v", in)
	}
	have("dates", "2.0.0")
	if in := StaleInstall(old, now); in != nil {
		t.Errorf("everything is installed: %+v", in)
	}
	if err := os.RemoveAll(filepath.Join(root, "node_modules", "icons-b")); err != nil {
		t.Fatal(err)
	}
	if StaleInstall(old, now) == nil {
		t.Error("a package the change adds is missing")
	}
}

func TestNativeKitReplacesOutdatedPackages(t *testing.T) {
	root := monorepo(t)
	write(t, filepath.Join(root, "node_modules", "axios", "package.json"), `{"version":"1.0.0"}`, 0o644)
	app, _ := DetectApp(root, "packages/ui/src/button.tsx")
	k := NativeKit(root, app, "packages/ui/src/button.tsx")
	if !strings.Contains(string(k.manifest), `"axios": "1.7.2"`) || len(k.Newer) != 1 || k.Newer[0] != "axios" {
		t.Errorf("the lock file's version should win: %v\n%s", k.Newer, k.manifest)
	}
}
