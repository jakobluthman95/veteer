package preview

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func files(t *testing.T, list map[string]string) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for p, content := range list {
		write(t, filepath.Join(root, p), content, 0o644)
	}
	return root
}

func monorepo(t *testing.T) string {
	return files(t, map[string]string{
		"package.json":                         `{"dependencies":{"react":"19.0.0","react-native":"0.79.0","axios":"^1.0.0","react-native-video":"^6.0.0","@acme/private":"^2.0.0"}}`,
		"pnpm-lock.yaml":                       "lockfileVersion: '9.0'\n\nimporters:\n\n  .:\n    dependencies:\n      axios:\n        specifier: ^1.0.0\n        version: 1.7.2\n      react:\n        specifier: 19.0.0\n        version: 19.0.0\n      react-native-video:\n        specifier: ^6.0.0\n        version: 6.1.0(react@19.0.0)\n      '@acme/private':\n        specifier: ^2.0.0\n        version: 2.3.4\n",
		"tsconfig.base.json":                   "{\n  // shared\n  \"compilerOptions\": {\"baseUrl\": \".\", \"paths\": {\"ui/*\": [\"packages/ui/src/*\"],}},\n}",
		"apps/mobile/package.json":             `{"name":"mobile","main":"src/main.tsx"}`,
		"apps/mobile/metro.config.js":          "",
		"apps/mobile/tsconfig.json":            `{"extends":"../../tsconfig.base.json"}`,
		"apps/mobile/src/main.tsx":             "import { AppRegistry } from 'react-native';\nimport Video from 'react-native-video';\nimport { Button } from 'ui/button';\n",
		"apps/mobile/env/shop/.env.dev":        "API=https://dev\nFLAVOR=shop\n",
		"apps/mobile/env/shop/.env.prod":       "API=https://live\n",
		"apps/mobile/env/clinic/.env.dev":      "API=https://dev2\n",
		"apps/mobile/android/app/build.gradle": "android {\n  productFlavors {\n    shop {\n      dimension 'x'\n    }\n    clinic {\n    }\n  }\n}\n",
		"packages/ui/src/button.tsx":           "import { Pressable } from 'react-native';\nimport axios from 'axios';\nimport { x } from '@acme/private/sub';\nimport { label } from './label';\nexport const Button = () => <Pressable />;\n",
		"packages/ui/src/label.ios.ts":         "import Config from 'react-native-config';\nexport const label = Config.API;\n",
		"packages/web/src/page.tsx":            "export const Page = () => <div />;\n",
		"patches/axios+1.7.2.patch":            "",
	})
}

func TestDetectsNativeApps(t *testing.T) {
	root := monorepo(t)
	for _, file := range []string{"apps/mobile/src/main.tsx", "packages/ui/src/button.tsx"} {
		app, err := DetectApp(root, file)
		if err != nil || app.Kind != Native || app.Dir != filepath.Join(root, "apps", "mobile") {
			t.Errorf("%s: %+v, %v", file, app, err)
		}
	}
	if app, err := DetectApp(root, "packages/web/src/page.tsx"); err == nil {
		t.Errorf("a web component was given to %+v", app)
	}
}

func TestViteAppsStayViteApps(t *testing.T) {
	root := files(t, map[string]string{
		"package.json":            `{"dependencies":{"react":"19.0.0","react-native":"0.79.0","vite":"7.0.0"}}`,
		"apps/web/package.json":   `{"name":"web","dependencies":{"react":"19.0.0","react-dom":"19.0.0","vite":"7.0.0"}}`,
		"apps/web/vite.config.ts": "",
		"apps/web/src/page.tsx":   "import { useState } from 'react';\nexport const Page = () => <div />;\n",
		"apps/app/package.json":   `{"name":"app"}`,
		"apps/app/app.config.ts":  "",
		"apps/app/src/home.tsx":   "export const Home = () => null;\n",
	})
	for file, kind := range map[string]string{"apps/web/src/page.tsx": "vite", "apps/app/src/home.tsx": Native} {
		if app, err := DetectApp(root, file); err != nil || app.Kind != kind {
			t.Errorf("%s: %+v, %v", file, app, err)
		}
	}
}

func TestNativeKit(t *testing.T) {
	root := monorepo(t)
	app, err := DetectApp(root, "packages/ui/src/button.tsx")
	if err != nil {
		t.Fatal(err)
	}
	k := NativeKit(root, app, "packages/ui/src/button.tsx")
	m := string(k.manifest)
	for _, want := range []string{`"axios": "1.7.2"`, `"@acme/private": "2.3.4"`, `"react": "19.0.0"`, `"react-native-web": "^0.21.0"`} {
		if !strings.Contains(m, want) {
			t.Errorf("the kit lacks %s:\n%s", want, m)
		}
	}
	if strings.Contains(m, "react-native-video") || !slices.Equal(k.StandIns, []string{"react-native-config", "react-native-video"}) {
		t.Errorf("phone-only packages should be replaced, got %v in\n%s", k.StandIns, m)
	}
	if len(k.patches) != 1 || k.patches[0].Package != "axios" {
		t.Errorf("patches: %+v", k.patches)
	}
	if strings.HasPrefix(k.Dir, root) {
		t.Errorf("the kit is inside the repo: %s", k.Dir)
	}
	if again := NativeKit(root, app, "packages/ui/src/button.tsx"); again.Dir != k.Dir {
		t.Error("the same packages should share a kit")
	}

	in := k.NeedsKit(root, app)
	if in == nil || !in.Kit || in.Dir != k.Dir || !strings.Contains(in.Command, "--ignore-scripts") {
		t.Fatalf("install: %+v", in)
	}
	write(t, k.done(), "", 0o600)
	if k.NeedsKit(root, app) != nil {
		t.Error("an installed kit shouldn't be installed again")
	}
}

func TestInstalledPackagesAreUsedAsTheyAre(t *testing.T) {
	root := monorepo(t)
	write(t, filepath.Join(root, "node_modules", "axios", "package.json"), `{"version":"1.7.2"}`, 0o644)
	app, _ := DetectApp(root, "packages/ui/src/button.tsx")
	if m := string(NativeKit(root, app, "packages/ui/src/button.tsx").manifest); strings.Contains(m, "axios") {
		t.Errorf("axios is installed already:\n%s", m)
	}
}

func TestVersions(t *testing.T) {
	for name, c := range map[string]struct{ file, text string }{
		"npm":        {"package-lock.json", `{"lockfileVersion":3,"packages":{"":{},"node_modules/a":{"version":"1.2.3"},"node_modules/@s/b":{"version":"4.5.6"}}}`},
		"yarn":       {"yarn.lock", "# yarn lockfile v1\n\n\na@^1.0.0:\n  version \"1.2.3\"\n\n\"@s/b@^4.0.0\":\n  version \"4.5.6\"\n"},
		"yarn berry": {"yarn.lock", "__metadata:\n  version: 8\n\n\"a@npm:^1.0.0\":\n  version: 1.2.3\n  resolution: \"a@npm:1.2.3\"\n\n\"@s/b@npm:^4.0.0\":\n  version: 4.5.6\n"},
		"bun":        {"bun.lock", "{\n  \"lockfileVersion\": 1,\n  \"packages\": {\n    \"a\": [\"a@1.2.3\", \"\", {}, \"sha\"],\n    \"@s/b\": [\"@s/b@4.5.6\", \"\", {}, \"sha\"],\n  }\n}\n"},
	} {
		root := files(t, map[string]string{"package.json": `{"dependencies":{"a":"^1.0.0","@s/b":"^4.0.0"}}`, c.file: c.text})
		v := ReadVersions(root, root)
		at := filepath.Join(root, "package.json")
		if a, b := v.Of("a", at), v.Of("@s/b", at); a != "1.2.3" || b != "4.5.6" {
			t.Errorf("%s: a %q, @s/b %q", name, a, b)
		}
	}
}

func TestResolveLocalPackages(t *testing.T) {
	root := files(t, map[string]string{
		"package.json":                  `{"workspaces":["libs/*"]}`,
		"babel.config.js":               "module.exports = { plugins: [['module-resolver', { alias: { '@app': './src' } }]] };\n",
		"src/theme/index.ts":            "",
		"libs/kit/package.json":         `{"name":"@acme/kit","main":"dist/index.js"}`,
		"libs/kit/src/index.ts":         "",
		"libs/kit/src/card.android.tsx": "",
		"libs/kit/src/card.tsx":         "",
	})
	m := ReadModules(root, root)
	for spec, want := range map[string]string{"@app/theme": "src/theme/index.ts", "@acme/kit": "libs/kit/src/index.ts", "@acme/kit/card": "libs/kit/src/card.tsx"} {
		if f, _ := m.Resolve(spec, filepath.Join(root, "src", "x.ts")); f != filepath.Join(root, want) {
			t.Errorf("%s is %s", spec, f)
		}
	}
	if _, external := m.Resolve("lodash", filepath.Join(root, "src", "x.ts")); !external {
		t.Error("lodash comes from a registry")
	}
}
