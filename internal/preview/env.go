package preview

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var envLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)

// exampleFiles are the env files a project shares, without real values.
var exampleFiles = []string{".env.example", ".env.sample", ".env.template", ".env.dist"}

// ExampleEnv returns the values of the app's example env file, and its name.
// It's the only env file Dogumentor reads. Values that the environment sets
// are left out.
func ExampleEnv(dir string) (map[string]string, string) {
	for _, name := range exampleFiles {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		out := parseEnv(string(b))
		for k := range out {
			if _, ok := os.LookupEnv(k); ok || !settable(k) {
				delete(out, k)
			}
		}
		if len(out) == 0 {
			return nil, ""
		}
		return out, name
	}
	return nil, ""
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// settable reports whether a preview may set a variable: not the ones that
// decide how the build tools themselves run.
func settable(name string) bool {
	switch name {
	case "PATH", "HOME", "NODE_OPTIONS", "NODE_PATH", "NODE_ENV", "NODE_EXTRA_CA_CERTS":
		return false
	}
	return envName.MatchString(name) && !strings.HasPrefix(name, "DYLD_") && !strings.HasPrefix(name, "LD_")
}

// previewEnv is what a preview runs with: the app's example values and, over
// them, the ones the user filled in.
func previewEnv(dir string, own map[string]string) map[string]string {
	out, _ := ExampleEnv(dir)
	if out == nil {
		out = map[string]string{}
	}
	for k, v := range own {
		if settable(k) {
			out[k] = v
		}
	}
	return out
}

// parseEnv reads the lines of an env file that have a plain value.
func parseEnv(text string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(text, "\n") {
		m := envLine.FindStringSubmatch(strings.TrimRight(l, "\r"))
		if m == nil {
			continue
		}
		v := strings.TrimSpace(m[2])
		if len(v) > 0 && strings.ContainsRune("\"'`", rune(v[0])) {
			end := strings.IndexByte(v[1:], v[0])
			if end < 0 {
				continue
			}
			v = v[1 : end+1]
		} else if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		} else if strings.HasPrefix(v, "#") {
			v = ""
		}
		if v != "" && !strings.Contains(v, "${") {
			out[m[1]] = v
		}
	}
	return out
}
