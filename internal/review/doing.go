package review

import (
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// The kinds of steps an agent takes that the app can follow.
const (
	DoingRead   = "read"
	DoingEdit   = "edit"
	DoingRun    = "run"
	DoingSearch = "search"
	DoingWeb    = "web"
	DoingAgent  = "agent" // it handed work to another agent
)

// Doing is one step an agent takes. Reads and edits have the full path of
// their File, and the lines if they're known; the others say in Text what
// they're about.
type Doing struct {
	Kind    string `json:"kind"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	EndLine int    `json:"endLine,omitempty"`
	Text    string `json:"text,omitempty"`
}

const maxDoing = 200

// doingFile is a step on a file, or nil without one.
func doingFile(kind, cwd, file string, line, count int) *Doing {
	if file == "" {
		return nil
	}
	if !filepath.IsAbs(file) {
		if cwd == "" {
			return nil
		}
		file = filepath.Join(cwd, file)
	}
	d := &Doing{Kind: kind, File: filepath.Clean(file)}
	if line > 0 {
		d.Line, d.EndLine = line, line+max(count, 1)-1
	}
	return d
}

// doingText is a step described by the first of texts that isn't empty.
func doingText(kind string, texts ...string) *Doing {
	for _, t := range texts {
		if t = strings.Join(strings.Fields(t), " "); t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > maxDoing {
			t = string([]rune(t)[:maxDoing]) + "…"
		}
		return &Doing{Kind: kind, Text: t}
	}
	return &Doing{Kind: kind}
}

// num reads a whole number the way str reads a string.
func num(m map[string]any, path ...string) int {
	var cur any = m
	for _, k := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return 0
		}
		cur = obj[k]
	}
	f, _ := cur.(float64)
	return int(f)
}

// patched finds the first run of new lines in a patch, given as hunks with
// newStart and lines. Where lines were only removed, it's the line there now.
func patched(hunks any) (line, count int) {
	list, _ := hunks.([]any)
	if len(list) == 0 {
		return 0, 0
	}
	hunk, _ := list[0].(map[string]any)
	lines, _ := hunk["lines"].([]any)
	at, first := num(hunk, "newStart"), 0
	for _, l := range lines {
		s, _ := l.(string)
		switch {
		case strings.HasPrefix(s, "+"):
			if count == 0 {
				first = at
			}
			count++
			at++
		case strings.HasPrefix(s, "-"):
			if first == 0 {
				first = at
			}
		default:
			if count > 0 {
				return first, count
			}
			if first > 0 {
				return first, 1
			}
			at++
		}
	}
	return first, count
}
