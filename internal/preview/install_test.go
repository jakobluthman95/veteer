package preview

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func workspace(t *testing.T, pnpm string) (string, App) {
	t.Helper()
	bin := t.TempDir()
	write(t, filepath.Join(bin, "node"), "#!/bin/sh\necho v24.0.0\n", 0o755)
	write(t, filepath.Join(bin, "pnpm"), "#!/bin/sh\n"+pnpm, 0o755)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	write(t, filepath.Join(root, "pnpm-workspace.yaml"), "packages: [apps/*]\n", 0o644)
	write(t, filepath.Join(root, "pnpm-lock.yaml"), "one\n", 0o644)
	write(t, filepath.Join(root, "apps", "site", "nuxt.config.ts"), "", 0o644)
	return root, App{Dir: filepath.Join(root, "apps", "site"), Kind: "nuxt"}
}

const installsNuxt = "echo \"args $*\"\nmkdir -p apps/site/node_modules/nuxt\necho '{}' > apps/site/node_modules/nuxt/package.json\n"

func TestInstallCommand(t *testing.T) {
	for _, c := range []struct {
		files []string
		want  string
	}{
		{[]string{"pnpm-lock.yaml"}, "pnpm install --frozen-lockfile"},
		{[]string{"pnpm-lock.yaml", "pnpm-workspace.yaml"}, "pnpm --filter '{./apps/site}...' install --frozen-lockfile"},
		{[]string{"yarn.lock"}, "yarn install --frozen-lockfile"},
		{[]string{"yarn.lock", ".yarnrc.yml"}, "yarn install --immutable"},
		{[]string{"package-lock.json"}, "npm ci"},
		{[]string{"bun.lock"}, "bun install --frozen-lockfile"},
	} {
		root := t.TempDir()
		for _, f := range c.files {
			write(t, filepath.Join(root, f), "", 0o644)
		}
		in := InstallFor(root, App{Dir: filepath.Join(root, "apps", "site"), Kind: "nuxt"})
		if in.Command != c.want || in.Dir != root || in.App != "apps/site" {
			t.Errorf("%v: %q in %s for %s", c.files, in.Command, in.Dir, in.App)
		}
	}
	root := t.TempDir()
	if in := InstallFor(root, App{Dir: filepath.Join(root, "site")}); in.Command != "npm install --no-package-lock" || in.Dir != filepath.Join(root, "site") {
		t.Errorf("no lock file: %q in %s", in.Command, in.Dir)
	}
}

func TestInstallThenPreview(t *testing.T) {
	root, app := workspace(t, installsNuxt)
	in := NeedsInstall(root, app)
	if in == nil || in.Outdated {
		t.Fatalf("missing packages: %+v", in)
	}
	var lines []string
	if err := NewInstalls().Run(in, func(l string) { lines = append(lines, l) }); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lines, "\n"); !strings.Contains(got, "args --filter {./apps/site}... install --frozen-lockfile") {
		t.Errorf("lines: %s", got)
	}
	if in := NeedsInstall(root, app); in != nil {
		t.Errorf("installed, but asked again: %+v", in)
	}
	write(t, filepath.Join(root, "pnpm-lock.yaml"), "two\n", 0o644)
	if in := NeedsInstall(root, app); in == nil || !in.Outdated {
		t.Errorf("a changed lock file: %+v", in)
	}
}

func TestInstallFails(t *testing.T) {
	root, app := workspace(t, "echo 'no access to the registry'\nexit 1\n")
	err := NewInstalls().Run(NeedsInstall(root, app), nil)
	if err == nil || !strings.Contains(err.Error(), "no access to the registry") {
		t.Fatalf("error: %v", err)
	}
	if NeedsInstall(root, app) == nil {
		t.Error("nothing was installed, but it isn't offered again")
	}
}

func TestStopInstall(t *testing.T) {
	root, app := workspace(t, installsNuxt+"echo waiting\nsleep 30\n")
	in := NeedsInstall(root, app)
	s := NewInstalls()
	start := time.Now()
	err := s.Run(in, func(l string) {
		if l == "waiting" {
			if !s.Running(in) {
				t.Error("not reported as running")
			}
			s.Stop(in.Dir)
		}
	})
	if !errors.Is(err, ErrInstallStopped) || time.Since(start) > 10*time.Second {
		t.Fatalf("stopping: %v after %s", err, time.Since(start))
	}
	if in := NeedsInstall(root, app); in == nil || in.Outdated {
		t.Errorf("a half-done install: %+v", in)
	}
}

func TestSatisfies(t *testing.T) {
	const nuxt = "^22.22.3 || ^24.15.0 || >=26.0.0"
	for _, c := range []struct {
		version, needs string
		want           bool
	}{
		{"22.14.0", nuxt, false}, {"22.22.3", nuxt, true}, {"24.22.0", nuxt, true}, {"25.1.0", nuxt, false}, {"27.0.0", nuxt, true},
		{"20.18.0", ">= 18 <21", true}, {"21.0.0", ">=18 <21", false}, {"18.4.1", "18.x", true}, {"18.4.1", "~18.3", false}, {"18.4.1", "something else", true},
	} {
		if got := satisfies(c.version, c.needs); got != c.want {
			t.Errorf("%s in %q: %v", c.version, c.needs, got)
		}
	}
}

func TestInstallSwitchesNode(t *testing.T) {
	root, app := workspace(t, `mkdir -p apps/site/node_modules/nuxt
echo '{"engines":{"node":"^24.15.0"}}' > apps/site/node_modules/nuxt/package.json
case "$PATH" in *v24.22.0*) echo fine;; *) echo "too old"; exit 1;; esac
`)
	write(t, filepath.Join(root, ".nvmrc"), "v22\n", 0o644)
	for _, v := range []string{"v22.14.0", "v24.22.0"} {
		write(t, filepath.Join(os.Getenv("HOME"), ".nvm", "versions", "node", v, "bin", "node"), "#!/bin/sh\n", 0o755)
	}
	if _, v, _ := FindNode(app.Dir, root); v != "v22.14.0" {
		t.Errorf("before the install: %s", v)
	}
	if err := NewInstalls().Run(NeedsInstall(root, app), nil); err != nil {
		t.Fatal(err)
	}
	if _, v, _ := FindNode(app.Dir, root); !strings.HasPrefix(v, "v24.22.0 (Nuxt doesn't support v22.14.0") {
		t.Errorf("after it: %s", v)
	}
}
