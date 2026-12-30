package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/board"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/envfile"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/settings"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Send types a message for the agent in a terminal, or keeps it until the
// agent is done, and says which.
func (s *TerminalService) Send(id, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", errors.New("the message is empty")
	}
	return s.send(id, text, func(error) {})
}

// TerminalPlace is the project a terminal's folder belongs to.
type TerminalPlace struct {
	// Root is the project's folder, "" when dir isn't in one.
	Root    string `json:"root"`
	Project string `json:"project"`
	Branch  string `json:"branch"`
	Ticket  string `json:"ticket"`
}

var ticketInBranch = regexp.MustCompile(`(?:^|/)([A-Za-z][A-Za-z0-9]*-\d{2,})(?:$|[-_/])`)

// Place describes the project dir belongs to.
func (s *TerminalService) Place(dir string) TerminalPlace {
	p := TerminalPlace{Project: filepath.Base(dir)}
	root, err := codereview.Root(dir)
	if err != nil {
		if st, err := settings.Load(); err == nil {
			for _, r := range st.Repos {
				if _, ok := within(r, dir); ok {
					p.Root, p.Project = r, filepath.Base(r)
				}
			}
		}
		return p
	}
	p.Root, p.Project, p.Branch = root, filepath.Base(root), codereview.Branch(root)
	if m := ticketInBranch.FindStringSubmatch(p.Branch); m != nil {
		p.Ticket = strings.ToUpper(m[1])
	}
	return p
}

// TerminalChanges are a project's changed files, the last changed first.
type TerminalChanges struct {
	Root   string `json:"root"`
	Folder bool   `json:"folder"`
	Branch string `json:"branch"`
	// Base is what the files are compared with, in words, and MergeBase the
	// commit to read their old versions from.
	Base      string        `json:"base"`
	MergeBase string        `json:"mergeBase"`
	Files     []ChangedFile `json:"files"`
}

// ChangedFile is a changed file and when it was last written.
type ChangedFile struct {
	codereview.FileChange
	Modified time.Time `json:"modified,omitzero"`
}

// Changes lists what changed in the project dir belongs to: since the last
// commit, or with branch since the branch left its base. It never asks
// GitHub, since it's called every few seconds.
func (s *TerminalService) Changes(dir string, branch bool) (*TerminalChanges, error) {
	p := s.Place(dir)
	if p.Root == "" {
		return nil, errors.New("this folder isn't a project: add it under Code review to follow its changes")
	}
	out := &TerminalChanges{Root: p.Root, Branch: p.Branch, Files: []ChangedFile{}}
	if !codereview.IsRepo(p.Root) {
		out.Folder, out.Base, out.MergeBase = true, "the snapshot", codereview.SnapshotBase
	} else if branch {
		base := codereview.DetectBase(p.Root, p.Branch, nil, rulesFor(p.Root))
		mb, err := codereview.MergeBase(p.Root, base.Ref)
		if err != nil {
			return nil, err
		}
		out.Base, out.MergeBase = base.Ref, mb
	} else {
		head, err := gitx.Git(p.Root, "rev-parse", "HEAD")
		if err != nil {
			return nil, errors.New("this repo has no commits yet")
		}
		out.Base, out.MergeBase = "the last commit", strings.TrimSpace(string(head))
	}
	files, err := codereview.Changes(p.Root, out.MergeBase)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		c := ChangedFile{FileChange: f}
		if info, err := os.Stat(filepath.Join(p.Root, f.Path)); err == nil {
			c.Modified = info.ModTime()
		}
		out.Files = append(out.Files, c)
	}
	slices.SortStableFunc(out.Files, func(a, b ChangedFile) int { return b.Modified.Compare(a.Modified) })
	return out, nil
}

// FollowedFile is the file an agent is at. File is its path in the project,
// "" when it's outside it or an env file: those aren't shown.
type FollowedFile struct {
	File  string `json:"file"`
	Text  string `json:"text"`
	Error string `json:"error"`
}

// Followed reads the file an agent in dir's project is at.
func (s *TerminalService) Followed(dir, file string) FollowedFile {
	root := s.Place(dir).Root
	if root == "" || envfile.Is(file) {
		return FollowedFile{}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return FollowedFile{}
	}
	path, err := filepath.EvalSymlinks(file)
	if err != nil || regular(path) == "" || envfile.Is(path) {
		return FollowedFile{}
	}
	rel, ok := within(realRoot, path)
	if !ok {
		return FollowedFile{}
	}
	out := FollowedFile{File: filepath.ToSlash(rel)}
	_, text, err := codereview.Versions(realRoot, "", codereview.FileChange{Path: out.File, Status: "untracked"})
	if err != nil {
		out.Error = err.Error()
	}
	out.Text = text
	return out
}

var bundledSnippets = []settings.Snippet{
	{Name: "Where are we?", Text: "Sum up where we are: what's done, what's left, and what you need from me."},
	{Name: "Check your work", Text: "Run the tests and type checks for what you changed in {project}, and fix what fails."},
	{Name: "Review my changes", Text: "Review the changes on {branch} in {project}. Tell me what should be fixed before it's merged, most important first. Don't change anything yet."},
	{Name: "Write a summary doc", Text: "Write a summary doc of what we did on {branch}, with Dogumentor's new_doc tool."},
}

func snippets(t settings.Terminal) []settings.Snippet {
	if t.Snippets == nil {
		return bundledSnippets
	}
	return t.Snippets
}

// SetSnippets saves the user's prompts; nil goes back to the bundled ones.
func (s *TerminalService) SetSnippets(list []settings.Snippet) (TerminalOptions, error) {
	for i := range list {
		list[i].Name, list[i].Text = strings.TrimSpace(list[i].Name), strings.TrimSpace(list[i].Text)
		if list[i].Name == "" || list[i].Text == "" {
			return TerminalOptions{}, errors.New("each prompt needs a name and a text")
		}
	}
	return s.change(func(t *settings.Terminal) { t.Snippets = list })
}

// SetStill turns the glow around the terminals off or on.
func (s *TerminalService) SetStill(still bool) (TerminalOptions, error) {
	return s.change(func(t *settings.Terminal) { t.Still = still })
}

// ContextPath is the full path of a doc or a board, for an agent to read.
func (s *TerminalService) ContextPath(kind, ref string) (string, error) {
	if kind == LinkBoard {
		if !board.Exists(s.dir, ref) {
			return "", errors.New("no board at " + ref)
		}
		return board.Path(s.dir, ref)
	}
	path, _, err := docs.ResolveDoc(s.dir, filepath.FromSlash(ref))
	return path, err
}

// OutputNote is output from a terminal to keep in a doc: a new one, or at
// the end of Doc.
type OutputNote struct {
	Dir    string `json:"dir"`
	Title  string `json:"title"`
	Ticket string `json:"ticket"`
	Note   string `json:"note"`
	Output string `json:"output"`
	Doc    string `json:"doc"`
}

// SaveOutput keeps output from a terminal in a doc and returns the doc. It
// only adds to docs that were made through Dogumentor.
func (s *TerminalService) SaveOutput(n OutputNote) (string, error) {
	title := strings.Join(strings.Fields(n.Title), " ")
	if title == "" {
		return "", errors.New("give it a title")
	}
	if strings.TrimSpace(n.Output) == "" {
		return "", errors.New("there's no output to save")
	}
	body := fenced(n.Output)
	if note := strings.TrimSpace(n.Note); note != "" {
		body = note + "\n\n" + body
	}
	if n.Doc == "" {
		p := s.Place(n.Dir)
		d, err := setup.Draft(setup.NewDoc{Type: "reference", Slug: title, Ticket: n.Ticket, Repo: p.Project, Branch: p.Branch,
			Title: title, Summary: "Output from a terminal in " + p.Project + ": " + title + ".", Sections: map[string]string{"Details": body}})
		if err != nil {
			return "", err
		}
		if _, err := setup.WriteNew(s.dir, d, "the app"); err != nil {
			return "", err
		}
		history.RecordFile(s.dir, d.Rel, history.Edit)
		return filepath.ToSlash(d.Rel), nil
	}
	path, rel, err := docs.ResolveDoc(s.dir, filepath.FromSlash(n.Doc))
	if err != nil {
		return "", err
	}
	if !docs.IsCreated(s.dir, rel) {
		return "", errors.New(rel + " wasn't made through Dogumentor, so it isn't changed")
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	history.RecordFile(s.dir, rel, history.Edit)
	text := strings.TrimRight(string(old), "\n") + "\n\n## " + title + "\n\n" + body + "\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return "", err
	}
	history.RecordFile(s.dir, rel, history.Edit)
	return filepath.ToSlash(rel), nil
}

// fenced is output as a code block, with a fence longer than any in it.
func fenced(output string) string {
	lines := strings.Split(strings.Trim(strings.ReplaceAll(output, "\r\n", "\n"), "\n"), "\n")
	fence := "```"
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
		for strings.Contains(l, fence) {
			fence += "`"
		}
	}
	return fence + "text\n" + strings.Join(lines, "\n") + "\n" + fence
}
