package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/jira"
	"github.com/jakobluthman95/dogumentor/internal/render"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/jakobluthman95/dogumentor/internal/tickets"
)

// EventTicketsChanged says that the login, the tickets or what was sent changed.
const EventTicketsChanged = "tickets:changed"

// EventTicketStarted tells the frontend to connect to a terminal that was
// started for a ticket, by its ID.
const EventTicketStarted = "tickets:started"

const (
	signInTime = 5 * time.Minute
	readTime   = time.Minute
	// targetStart is the target for a new agent in a terminal, before its ID.
	targetStart = "start:"
	maxAtOnce   = 10
)

// ticketSource is where tickets are read from.
type ticketSource interface {
	SignedIn() (bool, error)
	MayWrite() bool
	SignIn(ctx context.Context, open func(url string) error, write bool) error
	SignOut() error
	Sites(ctx context.Context) ([]jira.Site, error)
	Mine(ctx context.Context, site jira.Site, f jira.Fields) (tickets []jira.Ticket, more bool, err error)
	Issue(ctx context.Context, site jira.Site, key string, f jira.Fields) (*jira.Issue, error)

	Boards(ctx context.Context, site jira.Site, name string) ([]jira.Board, error)
	BoardFields(ctx context.Context, site jira.Site, board int) (jira.Fields, error)
	ActiveSprints(ctx context.Context, site jira.Site, b jira.Board) ([]jira.Sprint, error)
	OnBoard(ctx context.Context, site jira.Site, b jira.Board, sprints []jira.Sprint, f jira.Fields) (tickets []jira.Ticket, more bool, err error)
	Backlog(ctx context.Context, site jira.Site, b jira.Board, sprints []jira.Sprint, q jira.Search, f jira.Fields) (*jira.Page, error)

	Assign(ctx context.Context, site jira.Site, key string) error
	Unassign(ctx context.Context, site jira.Site, key string) error
	Label(ctx context.Context, site jira.Site, key string, add, remove []string) error
	SetNumber(ctx context.Context, site jira.Site, key, field string, value *float64) error
	Moves(ctx context.Context, site jira.Site, key string) (moves []jira.Move, completed string, err error)
	MoveTo(ctx context.Context, site jira.Site, key, move string, completed *float64) error
}

// sampleTickets replaces Jira in development builds; nil uses Jira.
var sampleTickets func() ticketSource

// TicketService shows the user's Jira tickets and hands them to agents. It
// changes a ticket only when the user presses something that says so.
type TicketService struct {
	client    ticketSource
	terminals *TerminalService
	focus     func()

	mu       sync.Mutex
	signedIn bool
	logins   int // counts sign-ins and sign-outs, so an older check is dropped
	loaded   bool
	cancel   context.CancelFunc // of the sign-in that's going on
	checking bool
	checked  chan struct{} // closed when the check that's going on ends
	problem  string
	saved    savedTickets
	went     map[string]string // the terminal each request went to
	mayWrite bool
	version  int // counts changes to the boards and tickets, so an older check is done again

	progress      map[string]*tickets.Progress
	pulls         map[string]pullCheck // by project folder
	opened        map[string]bool      // tickets that were looked at, to track those too
	tracking      bool
	trackAgain    bool
	githubProblem string
}

// savedTickets is what's kept between starts, so the list shows right away.
type savedTickets struct {
	Sites   []jira.Site     `json:"sites"`
	Site    string          `json:"site"`
	Tickets []jira.Ticket   `json:"tickets"`
	More    bool            `json:"more"`
	Checked time.Time       `json:"checked,omitzero"`
	Boards  []FollowedBoard `json:"boards"`
}

// Tickets is everything the Tickets page shows.
type Tickets struct {
	// Loaded is false until the keychain was read.
	Loaded    bool            `json:"loaded"`
	SignedIn  bool            `json:"signedIn"`
	SigningIn bool            `json:"signingIn"`
	Checking  bool            `json:"checking"`
	Checked   time.Time       `json:"checked,omitzero"`
	Error     string          `json:"error"`
	Sites     []jira.Site     `json:"sites"`
	Site      string          `json:"site"`
	Tickets   []jira.Ticket   `json:"tickets"`
	More      bool            `json:"more"`
	Sent      []tickets.Sent  `json:"sent"`
	Boards    []FollowedBoard `json:"boards"`
	// MayWrite: the user let Dogumentor change tickets.
	MayWrite bool `json:"mayWrite"`
	// Progress is how far the work is, by ticket.
	Progress      map[string]*tickets.Progress `json:"progress"`
	GitHubProblem string                       `json:"githubProblem"`
}

func newTicketService(terminals *TerminalService, focus func()) *TicketService {
	s := &TicketService{client: jira.New(), terminals: terminals, focus: focus}
	if sampleTickets != nil {
		if sample := sampleTickets(); sample != nil {
			s.client = sample
		}
	}
	if b, err := os.ReadFile(ticketsFile()); err == nil {
		_ = json.Unmarshal(b, &s.saved)
	}
	return s
}

func ticketsFile() string { return filepath.Join(setup.ConfigDir(), "jira.json") }

func (s *TicketService) ServiceStartup(context.Context, application.ServiceOptions) error {
	go func() {
		in, err := s.client.SignedIn()
		s.mu.Lock()
		s.signedIn, s.loaded, s.mayWrite = in, true, in && s.client.MayWrite()
		if err != nil {
			s.problem = err.Error()
		}
		s.mu.Unlock()
		s.emit()
		if in {
			_ = s.Refresh()
		}
	}()
	return nil
}

func (s *TicketService) emit() {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventTicketsChanged, "")
	}
}

// State returns the login, the tickets from the last check and what was sent.
func (s *TicketService) State() Tickets {
	sent := tickets.History()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range sent {
		sent[i].Terminal = s.went[sent[i].ID]
	}
	out := Tickets{Loaded: s.loaded, SignedIn: s.signedIn, SigningIn: s.cancel != nil, Checking: s.checking, Error: s.problem, Sent: sent,
		Sites: []jira.Site{}, Tickets: []jira.Ticket{}, Boards: []FollowedBoard{}, Progress: map[string]*tickets.Progress{},
		MayWrite: s.signedIn && s.mayWrite, GitHubProblem: s.githubProblem}
	if s.signedIn {
		out.Checked, out.Site, out.More = s.saved.Checked, s.saved.Site, s.saved.More
		out.Sites, out.Tickets = append(out.Sites, s.saved.Sites...), append(out.Tickets, s.saved.Tickets...)
		for _, b := range s.saved.Boards {
			if b.Site == s.saved.Site {
				out.Boards = append(out.Boards, b)
			}
		}
		maps.Copy(out.Progress, s.progress)
	}
	return out
}

// SignIn opens Atlassian's sign-in page in the browser and waits for it.
func (s *TicketService) SignIn() error { return s.signIn(s.client.MayWrite()) }

// AllowChanges signs in again, now with access to change tickets.
func (s *TicketService) AllowChanges() error { return s.signIn(true) }

func (s *TicketService) signIn(write bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), signInTime)
	defer cancel()
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		return errors.New("a sign-in is waiting in your browser already")
	}
	s.cancel, s.problem = cancel, ""
	s.mu.Unlock()
	s.emit()
	err := s.client.SignIn(ctx, func(url string) error { return application.Get().Browser.OpenURL(url) }, write)
	s.mu.Lock()
	s.cancel = nil
	if err == nil {
		s.signedIn, s.mayWrite, s.problem = true, s.client.MayWrite(), ""
		boards := slices.Clone(s.saved.Boards)
		for i := range boards {
			boards[i].Tickets, boards[i].Sprints = []jira.Ticket{}, []jira.Sprint{}
		}
		s.saved = savedTickets{Site: s.saved.Site, Boards: boards}
		s.logins++
	}
	s.mu.Unlock()
	s.emit()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return errors.New("the sign-in took too long. Try again")
	case ctx.Err() != nil:
		return nil
	case err != nil:
		return fmt.Errorf("couldn't sign in to Jira: %w", err)
	}
	if s.focus != nil {
		s.focus()
	}
	s.firstCheck()
	return nil
}

// firstCheck returns once the tickets were read after a sign-in, also when an
// older check was still going on.
func (s *TicketService) firstCheck() {
	for {
		s.mu.Lock()
		done, busy, checked := !s.signedIn || !s.saved.Checked.IsZero() || s.problem != "", s.checking, s.checked
		s.mu.Unlock()
		switch {
		case done:
			return
		case busy:
			<-checked
		default:
			_ = s.Refresh()
		}
	}
}

// CancelSignIn stops waiting for the browser.
func (s *TicketService) CancelSignIn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// SignOut forgets the login and the tickets kept on this computer.
func (s *TicketService) SignOut() error {
	if err := s.client.SignOut(); err != nil {
		return err
	}
	s.mu.Lock()
	s.signedIn, s.mayWrite, s.saved, s.problem = false, false, savedTickets{}, ""
	s.logins++
	s.mu.Unlock()
	err := os.Remove(ticketsFile())
	s.emit()
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// UseSite switches to another Atlassian site.
func (s *TicketService) UseSite(id string) error {
	s.mu.Lock()
	if !slices.ContainsFunc(s.saved.Sites, func(x jira.Site) bool { return x.ID == id }) {
		s.mu.Unlock()
		return errors.New("that site isn't yours")
	}
	s.saved.Site, s.saved.Tickets, s.saved.More = id, nil, false
	s.mu.Unlock()
	return s.Refresh()
}

// Refresh reads the user's tickets again. While that's going on, another call
// does nothing. A failure is part of State.
func (s *TicketService) Refresh() error {
	s.mu.Lock()
	if !s.signedIn || s.checking {
		s.mu.Unlock()
		return nil
	}
	s.checking, s.checked = true, make(chan struct{})
	next, login, version := s.saved, s.logins, s.version
	s.mu.Unlock()
	s.emit()
	ctx, cancel := context.WithTimeout(context.Background(), readTime)
	defer cancel()
	err := func() error {
		sites, err := s.client.Sites(ctx)
		if err != nil {
			return err
		}
		if len(sites) == 0 {
			return errors.New("your Atlassian account has no site with Jira")
		}
		next.Sites = sites
		if !slices.ContainsFunc(sites, func(x jira.Site) bool { return x.ID == next.Site }) {
			next.Site = sites[0].ID
		}
		next.Tickets, next.More, err = s.client.Mine(ctx, siteOf(next), fieldsFor(next, ""))
		if err == nil {
			next.Boards, err = s.readBoards(ctx, siteOf(next), next.Boards)
		}
		next.Checked = time.Now()
		return err
	}()
	s.mu.Lock()
	again := false
	s.checking = false
	close(s.checked)
	switch {
	case s.logins != login:
		again = s.signedIn
	case errors.Is(err, jira.ErrSignedOut):
		s.signedIn, s.problem = false, "Your Jira login has ended. Sign in again."
	case err != nil:
		s.problem = err.Error()
	case s.saved.Site != "" && s.saved.Site != next.Site && slices.ContainsFunc(next.Sites, func(x jira.Site) bool { return x.ID == s.saved.Site }):
		again = true // the user switched sites meanwhile
	case s.version != version:
		again = true
	default:
		s.problem, s.saved = "", next
		if err := saveTickets(next); err != nil {
			s.problem = "Couldn't keep the tickets for the next start: " + err.Error()
		}
	}
	s.mu.Unlock()
	s.emit()
	if again {
		return s.Refresh()
	}
	s.Track()
	return nil
}

func saveTickets(t savedTickets) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(setup.ConfigDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(ticketsFile(), b, 0o600)
}

func siteOf(t savedTickets) jira.Site {
	for _, x := range t.Sites {
		if x.ID == t.Site {
			return x
		}
	}
	return jira.Site{}
}

func (s *TicketService) issue(ctx context.Context, key string) (*jira.Issue, error) {
	s.mu.Lock()
	site, f := siteOf(s.saved), fieldsFor(s.saved, key)
	in := s.signedIn
	s.mu.Unlock()
	if !in || site.ID == "" {
		return nil, jira.ErrSignedOut
	}
	i, err := s.client.Issue(ctx, site, key, f)
	return i, s.ended(err)
}

// ended notices that a login doesn't work anymore, and passes the error on.
func (s *TicketService) ended(err error) error {
	if errors.Is(err, jira.ErrSignedOut) {
		s.mu.Lock()
		s.signedIn, s.problem = false, "Your Jira login has ended. Sign in again."
		s.mu.Unlock()
		s.emit()
	}
	return err
}

// TicketView is a ticket ready to show, and what there is about it here.
type TicketView struct {
	Issue       *jira.Issue     `json:"issue"`
	Description string          `json:"description"`
	Comments    []TicketComment `json:"comments"`
	// HasPoints and HasCompleted: the story point fields are known.
	HasPoints    bool `json:"hasPoints"`
	HasCompleted bool `json:"hasCompleted"`
}

// TicketComment is a comment as HTML.
type TicketComment struct {
	Author  string    `json:"author"`
	Created time.Time `json:"created,omitzero"`
	HTML    string    `json:"html"`
}

// Ticket reads one ticket.
func (s *TicketService) Ticket(key string) (*TicketView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTime)
	defer cancel()
	i, err := s.issue(ctx, key)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	f := fieldsFor(s.saved, key)
	if s.opened == nil {
		s.opened = map[string]bool{}
	}
	fresh := !s.opened[i.Key]
	s.opened[i.Key] = true
	s.mu.Unlock()
	if fresh {
		s.Track()
	}
	out := &TicketView{Issue: i, Comments: []TicketComment{}, HasPoints: f.Points != "", HasCompleted: f.Completed != ""}
	html := func(md string) string {
		b, err := render.ToHTML([]byte(md), "ticket.md")
		if err != nil {
			return ""
		}
		return string(b)
	}
	out.Description = html(i.Description)
	for _, c := range i.Comments {
		out.Comments = append(out.Comments, TicketComment{Author: c.Author, Created: c.Created, HTML: html(c.Body)})
	}
	return out, nil
}

// TicketTraces is what there is about a ticket on this computer.
type TicketTraces struct {
	Docs      []LinkedDoc    `json:"docs"`
	Branches  []TicketBranch `json:"branches"`
	Terminals []string       `json:"terminals"`
	Sent      []tickets.Sent `json:"sent"`
}

// TicketBranch is a branch for a ticket in one of the projects.
type TicketBranch struct {
	Project string `json:"project"`
	Branch  string `json:"branch"`
}

// Traces finds the docs, branches, terminals and requests about a ticket.
func (s *TicketService) Traces(key string) TicketTraces {
	out := TicketTraces{Docs: s.terminals.TicketDocs(key), Branches: []TicketBranch{}, Terminals: []string{}, Sent: []tickets.Sent{}}
	for _, root := range listedRepos() {
		if !codereview.IsRepo(root) {
			continue
		}
		for _, b := range tickets.Branches(root, key) {
			out.Branches = append(out.Branches, TicketBranch{Project: filepath.Base(root), Branch: b})
		}
	}
	for _, t := range s.terminals.sessions.List() {
		if s.terminals.Place(t.Dir).Ticket == key {
			out.Terminals = append(out.Terminals, t.ID)
		}
	}
	for _, r := range tickets.History() {
		if slices.Contains(r.Keys, key) {
			out.Sent = append(out.Sent, r)
		}
	}
	return out
}

// TicketPlaces says how a project can be worked in.
type TicketPlaces struct {
	Repo    bool     `json:"repo"`
	Branch  string   `json:"branch"`
	Changed bool     `json:"changed"`
	Bases   []string `json:"bases"`
	Base    string   `json:"base"`
	// Suggested is a branch name for the tickets.
	Suggested string `json:"suggested"`
}

// Places looks at a project before tickets are sent to an agent there.
func (s *TicketService) Places(root, key, summary string) (*TicketPlaces, error) {
	if !slices.Contains(listedRepos(), root) {
		return nil, errors.New("add the project under Code review first")
	}
	out := &TicketPlaces{Bases: []string{}, Suggested: tickets.BranchName(key, summary)}
	if !codereview.IsRepo(root) {
		return out, nil
	}
	out.Repo, out.Branch, out.Bases = true, codereview.Branch(root), tickets.Bases(root, rulesFor(root))
	out.Changed, _ = tickets.Changed(root)
	if len(out.Bases) > 0 {
		out.Base = out.Bases[0]
	}
	return out, nil
}

// TicketSend asks an agent to do something with tickets.
type TicketSend struct {
	Keys []string `json:"keys"`
	// Together gives all tickets to one agent, else each gets its own.
	Together bool          `json:"together"`
	Task     tickets.Task  `json:"task"`
	Root     string        `json:"root"`
	Place    tickets.Place `json:"place"`
	Branch   string        `json:"branch"`
	Base     string        `json:"base"`
	Note     string        `json:"note"`
	Doc      bool          `json:"doc"`
	// Target is an agent to start ("start:" and its ID), one that's running
	// (see ReviewService.Targets), or "" to only get the text.
	Target string `json:"target"`
}

// TicketSent is how one request went.
type TicketSent struct {
	Keys     []string `json:"keys"`
	Dir      string   `json:"dir"`
	Branch   string   `json:"branch"`
	Terminal string   `json:"terminal"`
	Text     string   `json:"text"`
	Delivery string   `json:"delivery"`
	Notes    []string `json:"notes"`
	Error    string   `json:"error"`
}

func (r *TicketSend) groups() [][]string {
	if r.Together || len(r.Keys) == 1 {
		return [][]string{r.Keys}
	}
	var out [][]string
	for _, k := range r.Keys {
		out = append(out, []string{k})
	}
	return out
}

// check refuses what can't work, before anything is made.
func (r *TicketSend) check() error {
	r.Note = strings.TrimSpace(r.Note)
	switch {
	case len(r.Keys) == 0:
		return errors.New("pick a ticket first")
	case len(r.Keys) > maxAtOnce:
		return fmt.Errorf("send at most %d tickets at once", maxAtOnce)
	case !r.Task.Valid():
		return fmt.Errorf("unknown task %q", r.Task)
	case !slices.Contains(listedRepos(), r.Root):
		return errors.New("pick a project")
	}
	seen := map[string]bool{}
	for _, k := range r.Keys {
		if !jira.ValidKey(k) || seen[k] {
			return fmt.Errorf("%q isn't a ticket number, or it's there twice", k)
		}
		seen[k] = true
	}
	if r.Task != tickets.Work {
		r.Place = tickets.Here
	}
	if len(r.groups()) > 1 {
		if !strings.HasPrefix(r.Target, targetStart) {
			return errors.New("one agent per ticket needs new agents. Pick one to start, or give all tickets to one agent")
		}
		if r.Task == tickets.Work && r.Place != tickets.Worktree {
			return errors.New("agents that work at the same time need a worktree each. Use worktrees, or give all tickets to one agent")
		}
		r.Branch = ""
	}
	if id, ok := strings.CutPrefix(r.Target, targetStart); ok {
		if err := startable(id); err != nil {
			return err
		}
	}
	return nil
}

// Send reads the tickets, prepares the place to work in and hands them over.
func (s *TicketService) Send(r TicketSend) ([]TicketSent, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	issues := map[string]*jira.Issue{}
	for _, k := range r.Keys {
		i, err := s.issue(ctx, k)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		issues[k] = i
	}
	out := []TicketSent{}
	for _, keys := range r.groups() {
		res := TicketSent{Keys: keys, Notes: []string{}}
		if err := s.sendOne(ctx, &r, keys, issues, &res); err != nil {
			res.Error = err.Error()
		}
		out = append(out, res)
	}
	s.emit()
	s.Track()
	return out, nil
}

func (s *TicketService) sendOne(ctx context.Context, r *TicketSend, keys []string, issues map[string]*jira.Issue, res *TicketSent) error {
	branch := r.Branch
	if branch == "" {
		branch = tickets.BranchName(keys[0], issues[keys[0]].Summary)
	}
	ws, err := tickets.Prepare(ctx, r.Root, r.Place, branch, r.Base)
	if err != nil {
		return err
	}
	res.Dir, res.Branch, res.Notes = ws.Dir, ws.Branch, ws.Notes
	req := &tickets.Request{Base: ws.Base, Note: r.Note, Doc: r.Doc, Sent: tickets.Sent{Keys: keys, Task: r.Task, Project: filepath.Base(r.Root), Root: r.Root,
		Dir: ws.Dir, Branch: ws.Branch, Worktree: r.Place == tickets.Worktree, Created: time.Now()}}
	for _, k := range keys {
		req.Issues = append(req.Issues, issues[k])
	}
	if res.Text, err = tickets.Write(req); err != nil {
		return err
	}
	if err := s.deliver(ctx, r.Target, ws.Dir, res); err != nil {
		// A worktree is remembered even so, or nobody could remove it here.
		if req.Worktree {
			_ = tickets.Remember(req.Sent)
		}
		return err
	}
	if res.Terminal != "" {
		s.mu.Lock()
		if s.went == nil {
			s.went = map[string]string{}
		}
		s.went[req.ID] = res.Terminal
		s.mu.Unlock()
	}
	if id, ok := strings.CutPrefix(r.Target, targetStart); ok {
		req.Agent = agents.Label(id)
	}
	return tickets.Remember(req.Sent)
}

func (s *TicketService) deliver(ctx context.Context, target, dir string, res *TicketSent) error {
	if id, ok := strings.CutPrefix(target, targetStart); ok {
		info, note, err := s.terminals.startWith(dir, id, res.Text, func(error) {})
		res.Terminal, res.Delivery = info.ID, note
		return err
	}
	if handle, ok := strings.CutPrefix(target, review.TargetOrca); ok {
		if err := review.OrcaSend(ctx, handle, res.Text); err != nil {
			return err
		}
		res.Delivery = "Sent to the agent in Orca."
		return nil
	}
	if id, ok := strings.CutPrefix(target, review.TargetTerm); ok {
		note, err := s.terminals.send(id, res.Text, func(error) {})
		res.Terminal, res.Delivery = id, note
		return err
	}
	if id, ok := strings.CutPrefix(target, review.TargetSession); ok {
		if err := review.SessionSend(ctx, id, res.Text); err != nil {
			return err
		}
		res.Delivery = "Sent to the session. If it asks you to allow the message, allow it there."
		return nil
	}
	if target != "" {
		return errors.New("tickets can't be sent to that agent. Copy the request instead")
	}
	res.Delivery = "Ready to copy."
	return nil
}

// RemoveWorktree deletes a worktree made for a ticket and keeps its branch.
func (s *TicketService) RemoveWorktree(dir string) error {
	for _, t := range s.terminals.sessions.List() {
		if _, inside := within(dir, t.Dir); inside {
			return errors.New("a terminal is open in the worktree. Close it first")
		}
	}
	if err := tickets.RemoveWorktree(dir); err != nil {
		return err
	}
	defer s.Track()
	defer s.emit()
	return tickets.ForgetWorktree(dir)
}
