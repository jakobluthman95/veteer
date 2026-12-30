package main

import (
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/settings"
	"github.com/jakobluthman95/dogumentor/internal/tickets"
)

func TestTicketSendCheck(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	if _, err := settings.Update(func(s *settings.Settings) { s.Repos = []string{root} }); err != nil {
		t.Fatal(err)
	}
	ok := TicketSend{Keys: []string{"APP-1", "APP-2"}, Task: tickets.Work, Root: root, Place: tickets.Worktree, Target: "start:codex", Branch: "mine"}
	if err := ok.check(); err != nil || ok.Branch != "" || len(ok.groups()) != 2 {
		t.Fatalf("%+v: %v", ok, err)
	}
	for name, c := range map[string]struct {
		change func(*TicketSend)
		want   string
	}{
		"no tickets":          {func(r *TicketSend) { r.Keys = nil }, "pick a ticket"},
		"the same twice":      {func(r *TicketSend) { r.Keys = []string{"APP-1", "APP-1"} }, "twice"},
		"a path":              {func(r *TicketSend) { r.Keys = []string{"../x"} }, "isn't a ticket"},
		"another folder":      {func(r *TicketSend) { r.Root = "/" }, "pick a project"},
		"one shared branch":   {func(r *TicketSend) { r.Place = tickets.Branch }, "worktree each"},
		"one shared folder":   {func(r *TicketSend) { r.Place = tickets.Here }, "worktree each"},
		"one running agent":   {func(r *TicketSend) { r.Target = "terminal:1" }, "needs new agents"},
		"an unknown agent":    {func(r *TicketSend) { r.Target = "start:nobody" }, "can't start"},
		"an agent without it": {func(r *TicketSend) { r.Target = "start:zed" }, "can't start"},
		"an unknown task":     {func(r *TicketSend) { r.Task = "guess" }, "unknown task"},
	} {
		r := ok
		c.change(&r)
		if err := r.check(); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	read := ok
	read.Task = tickets.Investigate
	if err := read.check(); err != nil || read.Place != tickets.Here {
		t.Errorf("investigating: %+v, %v", read, err)
	}
	together := ok
	together.Together, together.Place, together.Target = true, tickets.Branch, "terminal:1"
	if err := together.check(); err != nil || len(together.groups()) != 1 {
		t.Errorf("together: %v", err)
	}
}
