package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/board"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/pr-review"
	"github.com/jakobluthman95/dogumentor/internal/search"
)

// What a piece of terminal output can point to.
const (
	LinkFile   = "file"
	LinkDoc    = "doc"
	LinkBoard  = "board"
	LinkTicket = "ticket"
	LinkPR     = "pr"
)

// TerminalLink is what a piece of terminal output points to. Text is the
// piece as it was asked for.
type TerminalLink struct {
	Text  string `json:"text"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Path is a file's full path and Line the line named after it. Root is
	// its project and File the path in there, if it's in one.
	Path string `json:"path"`
	Line int    `json:"line"`
	Root string `json:"root"`
	File string `json:"file"`
	// Ref is a doc or board in the docs folder.
	Ref string `json:"ref"`
	// Docs are the docs about a ticket.
	Docs []LinkedDoc `json:"docs"`
	// Repo and Number name a pull request (or an issue: GitHub numbers them
	// together), and Worktree is where it was imported, if it was.
	Repo     string `json:"repo"`
	Number   int    `json:"number"`
	Worktree string `json:"worktree"`
}

// LinkedDoc is a doc about a ticket. Own says Dogumentor made it, so output
// can be added to it.
type LinkedDoc struct {
	Rel     string `json:"rel"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Own     bool   `json:"own"`
}

var (
	ticketRef = regexp.MustCompile(`^[A-Z][A-Z0-9]+-\d+$`)
	prRef     = regexp.MustCompile(`^#(\d{1,7})$`)
	lineRef   = regexp.MustCompile(`^(.+?)(?::(\d+)(?::\d+)?|\((\d+)(?:,\d+)?\))$`)
)

const maxRefs = 40

// Links finds what pieces of a terminal's output point to, seen from the
// folder dir. Pieces that point to nothing are left out.
func (s *TerminalService) Links(dir string, refs []string) []TerminalLink {
	out := []TerminalLink{}
	root, _ := codereview.Root(dir)
	for _, ref := range refs[:min(len(refs), maxRefs)] {
		var l *TerminalLink
		switch {
		case ticketRef.MatchString(ref):
			if found := s.TicketDocs(ref); len(found) > 0 {
				l = &TerminalLink{Kind: LinkTicket, Title: ref, Docs: found}
			}
		case prRef.MatchString(ref):
			l = prLink(root, ref)
		default:
			l = s.fileLink(dir, root, ref)
		}
		if l != nil {
			l.Text = ref
			if l.Docs == nil {
				l.Docs = []LinkedDoc{}
			}
			out = append(out, *l)
		}
	}
	return out
}

// TicketDocs lists the docs about a ticket.
func (s *TerminalService) TicketDocs(ticket string) []LinkedDoc {
	out := []LinkedDoc{}
	if ticket = strings.ToUpper(strings.TrimSpace(ticket)); ticket == "" {
		return out
	}
	for _, r := range search.Find(s.dir, search.Query{Ticket: ticket}, 8) {
		rel := filepath.ToSlash(r.Path)
		out = append(out, LinkedDoc{Rel: rel, Title: r.Title, Summary: strings.TrimSpace(r.Meta.Summary), Own: docs.IsCreated(s.dir, rel)})
	}
	return out
}

func prLink(root, ref string) *TerminalLink {
	if root == "" {
		return nil
	}
	n, _ := strconv.Atoi(ref[1:])
	repo := ""
	if imp := prreview.ImportedAt(root); imp != nil {
		repo = imp.Repo
	} else if owner, name, err := codereview.GitHubRepo(root); err == nil {
		repo = owner + "/" + name
	}
	if repo == "" || n == 0 {
		return nil
	}
	l := &TerminalLink{Kind: LinkPR, Repo: repo, Number: n}
	for _, r := range prreview.LoadState().Requests {
		if r.Number == n && strings.EqualFold(r.Repo, repo) {
			l.Title = r.Title
		}
	}
	for _, imp := range prreview.Imports() {
		if imp.Number == n && strings.EqualFold(imp.Repo, repo) {
			l.Title, l.Worktree = imp.Title, imp.Worktree
		}
	}
	return l
}

func (s *TerminalService) fileLink(dir, root, ref string) *TerminalLink {
	name, line := ref, 0
	path := findFile(dir, root, s.dir, name)
	if path == "" {
		m := lineRef.FindStringSubmatch(ref)
		if m == nil {
			return nil
		}
		name = m[1]
		line, _ = strconv.Atoi(m[2] + m[3])
		if path = findFile(dir, root, s.dir, name); path == "" {
			return nil
		}
	}
	l := &TerminalLink{Kind: LinkFile, Path: path, Line: line, Title: filepath.Base(path)}
	if rel, ok := within(s.dir, path); ok && !hidden(rel) {
		switch {
		case docs.IsMarkdown(path):
			l.Kind, l.Ref = LinkDoc, filepath.ToSlash(rel)
			if b, err := os.ReadFile(path); err == nil {
				l.Title = docs.Title(rel, docs.StripFrontmatter(b))
			}
			return l
		case board.IsBoard(path):
			l.Kind, l.Ref = LinkBoard, filepath.ToSlash(rel)
			return l
		}
	}
	if root != "" {
		if rel, ok := within(root, path); ok {
			l.Root, l.File = root, filepath.ToSlash(rel)
		}
	}
	return l
}

func within(dir, path string) (string, bool) {
	rel, err := filepath.Rel(dir, path)
	return rel, err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// findFile looks for a file the way a person would read its name: from the
// folder, from the project, in the docs folder, and last as the only file in
// the project whose path ends like that.
func findFile(dir, root, docsDir, name string) string {
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		name = filepath.Join(home, rest)
	}
	if filepath.IsAbs(name) {
		return regular(filepath.Clean(name))
	}
	for _, base := range []string{dir, root, docsDir} {
		if base == "" {
			continue
		}
		if p := regular(filepath.Join(base, name)); p != "" {
			return p
		}
	}
	if root == "" || strings.HasPrefix(name, ".") {
		return ""
	}
	end, found := "/"+filepath.ToSlash(filepath.Clean(name)), ""
	for _, f := range projectFiles(root) {
		if strings.HasSuffix("/"+f, end) {
			if found != "" {
				return ""
			}
			found = f
		}
	}
	if found == "" {
		return ""
	}
	return regular(filepath.Join(root, found))
}

func regular(path string) string {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

var listed struct {
	sync.Mutex
	root  string
	at    time.Time
	files []string
}

// projectFiles lists a repo's files. It remembers the last list for a few
// seconds, as the pointer moves over many names in a row.
func projectFiles(root string) []string {
	listed.Lock()
	defer listed.Unlock()
	if listed.root == root && time.Since(listed.at) < 10*time.Second {
		return listed.files
	}
	b, err := gitx.Git(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil
	}
	listed.root, listed.at = root, time.Now()
	listed.files = strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
	return listed.files
}

// OpenFile opens a file from a terminal's output at a line in the user's
// editor.
func (s *TerminalService) OpenFile(path string, line int) error {
	if !filepath.IsAbs(path) || regular(path) == "" {
		return errors.New(path + " isn't there anymore")
	}
	if code, err := exec.LookPath("code"); err == nil {
		at := path
		if line > 0 {
			at += ":" + strconv.Itoa(line)
		}
		return exec.Command(code, "--goto", at).Start()
	}
	return exec.Command("open", "-t", path).Run()
}
