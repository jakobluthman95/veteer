// Package envfile keeps the values in env files away from agents: it tells
// which files are env files, and hides the values in text taken from them.
package envfile

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Hidden stands where a value was.
const Hidden = "(hidden)"

var shared = regexp.MustCompile(`(?i)(^|[._-])(example|sample|template|dist|defaults|schema)([._-]|$)`)

// Is reports whether a file is an env file with values of its own. The
// examples that projects share in Git aren't.
func Is(file string) bool {
	name := strings.ToLower(path.Base(filepath.ToSlash(file)))
	if name != ".env" && name != ".envrc" && !strings.HasPrefix(name, ".env.") && !strings.HasSuffix(name, ".env") {
		return false
	}
	return !shared.MatchString(name)
}

var (
	assignment = regexp.MustCompile(`^(\s*(?:#\s*)?(?:export\s+)?[A-Za-z_][\w.-]*\s*[=:]\s*)(.*)$`)
	comment    = regexp.MustCompile(`^\s*#`)
)

// Mask hides the values in lines of an env file, and keeps the names. A
// line that is neither a setting nor a comment may be the rest of a value,
// so all of it is hidden.
func Mask(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		l = strings.TrimSuffix(l, "\r")
		switch m := assignment.FindStringSubmatch(l); {
		case m != nil && strings.TrimSpace(m[2]) != "":
			lines[i] = m[1] + Hidden
		case m != nil, comment.MatchString(l), strings.TrimSpace(l) == "":
			lines[i] = l
		default:
			lines[i] = Hidden
		}
	}
	return strings.Join(lines, "\n")
}

// MaskIn is Mask for text from file, when file is an env file.
func MaskIn(file, text string) string {
	if text == "" || !Is(file) {
		return text
	}
	return Mask(text)
}
