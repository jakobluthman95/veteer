package preview

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var envLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)

// ExampleEnv returns the values of the app's example env file, and its name,
// for an app that has no .env of its own, as in an imported pull request:
// .env files aren't in git, but examples of them often are. Values that the
// environment or another env file sets are left out.
func ExampleEnv(dir string) (map[string]string, string) {
	if fileExists(filepath.Join(dir, ".env")) || fileExists(filepath.Join(dir, ".env.local")) {
		return nil, ""
	}
	for _, name := range []string{".env.example", ".env.sample", ".env.template", ".env.dist"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		out := parseEnv(string(b))
		for _, own := range []string{".env.development", ".env.development.local"} {
			if b, err := os.ReadFile(filepath.Join(dir, own)); err == nil {
				for k := range parseEnv(string(b)) {
					delete(out, k)
				}
			}
		}
		for k := range out {
			if _, ok := os.LookupEnv(k); ok || k == "NODE_OPTIONS" || k == "NODE_PATH" || k == "NODE_ENV" {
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
