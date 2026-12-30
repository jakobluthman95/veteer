package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const problemsMax = 30

func (p *Page) problem(text string) {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > nameMax {
		text = string(r[:nameMax]) + "…"
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if text == "" || slices.Contains(p.problems, text) {
		return
	}
	if p.problems = append(p.problems, text); len(p.problems) > problemsMax {
		p.problems = p.problems[1:]
	}
}

// Problems are the errors and warnings since the page was opened, the latest
// 30.
func (p *Page) Problems() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.problems)
}

func (p *Page) watch(ctx context.Context) error {
	p.b.c.handle(p.session, "Runtime.executionContextsCleared", func(json.RawMessage) {
		p.mu.Lock()
		p.problems = nil
		p.mu.Unlock()
	})
	p.b.c.handle(p.session, "Runtime.consoleAPICalled", func(raw json.RawMessage) {
		var c struct {
			Type string `json:"type"`
			Args []struct {
				Value       any    `json:"value"`
				Description string `json:"description"`
			} `json:"args"`
		}
		if json.Unmarshal(raw, &c) != nil || (c.Type != "error" && c.Type != "warning" && c.Type != "assert") {
			return
		}
		words := []string{c.Type + ":"}
		for _, a := range c.Args {
			if a.Description != "" {
				words = append(words, a.Description)
			} else if a.Value != nil {
				words = append(words, fmt.Sprint(a.Value))
			}
		}
		p.problem(strings.Join(words, " "))
	})
	p.b.c.handle(p.session, "Runtime.exceptionThrown", func(raw json.RawMessage) {
		var e struct {
			Details struct {
				Text      string `json:"text"`
				Exception struct {
					Description string `json:"description"`
				} `json:"exception"`
			} `json:"exceptionDetails"`
		}
		if json.Unmarshal(raw, &e) == nil {
			p.problem("error: " + e.Details.Text + " " + e.Details.Exception.Description)
		}
	})
	p.b.c.handle(p.session, "Log.entryAdded", func(raw json.RawMessage) {
		var l struct {
			Entry struct {
				Level string `json:"level"`
				Text  string `json:"text"`
				URL   string `json:"url"`
			} `json:"entry"`
		}
		if json.Unmarshal(raw, &l) == nil && (l.Entry.Level == "error" || l.Entry.Level == "warning") {
			p.problem(l.Entry.Level + ": " + l.Entry.Text + " " + l.Entry.URL)
		}
	})
	return p.call(ctx, "Log.enable", nil, nil)
}
