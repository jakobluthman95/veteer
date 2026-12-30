package codereview

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/github"
)

// Pull is a pull request in any state.
type Pull struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	State  string `json:"state"` // "open", "merged" or "closed"
	Draft  bool   `json:"draft"`
	// Review is "approved", "changes", "required" or "".
	Review string    `json:"review"`
	Base   string    `json:"base"`
	Head   string    `json:"head"`
	Merged time.Time `json:"merged,omitzero"`
}

// PullQuery asks for the pull request of a branch, or without one, for those
// that have Text in the title or the branch name.
type PullQuery struct {
	Branch string
	Text   string
}

type pullNode struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	State       string    `json:"state"`
	Draft       bool      `json:"isDraft"`
	Review      string    `json:"reviewDecision"`
	Base        string    `json:"baseRefName"`
	Head        string    `json:"headRefName"`
	Merged      time.Time `json:"mergedAt"`
	OtherOrigin bool      `json:"isCrossRepository"`
}

const pullFields = `nodes { ... on PullRequest { number title url state isDraft reviewDecision baseRefName headRefName mergedAt isCrossRepository } }`

// FindPulls looks up several pull requests of a repo in one go. A query
// without a match has no entry in the answer.
func FindPulls(owner, name string, queries []PullQuery) (map[PullQuery]Pull, error) {
	out := map[PullQuery]Pull{}
	if len(queries) == 0 {
		return out, nil
	}
	vars := map[string]any{"owner": owner, "name": name}
	var params, repo, search strings.Builder
	for i, q := range queries {
		fmt.Fprintf(&params, ", $q%d: String!", i)
		if q.Branch != "" {
			vars[fmt.Sprintf("q%d", i)] = q.Branch
			fmt.Fprintf(&repo, " q%d: pullRequests(headRefName: $q%d, first: 10, orderBy: {field: CREATED_AT, direction: DESC}) { %s }", i, i, pullFields)
		} else {
			vars[fmt.Sprintf("q%d", i)] = fmt.Sprintf(`repo:%s/%s is:pr "%s"`, owner, name, strings.ReplaceAll(q.Text, `"`, ""))
			fmt.Fprintf(&search, " q%d: search(query: $q%d, type: ISSUE, first: 10) { %s }", i, i, pullFields)
		}
	}
	query := "query($owner: String!, $name: String!" + params.String() + ") { repository(owner: $owner, name: $name) { id" + repo.String() + " }" + search.String() + " }"
	type nodes struct {
		Nodes []pullNode `json:"nodes"`
	}
	var data map[string]any
	if err := github.GraphQL(query, vars, &data); err != nil {
		return nil, err
	}
	inRepo, _ := data["repository"].(map[string]any)
	for i, q := range queries {
		from := data
		if q.Branch != "" {
			from = inRepo
		}
		var found nodes
		if err := recode(from[fmt.Sprintf("q%d", i)], &found); err != nil {
			return nil, err
		}
		if p, ok := pickPull(found.Nodes, q); ok {
			out[q] = p
		}
	}
	return out, nil
}

// pickPull takes the open pull request, else the one merged last, else the
// newest that was closed.
func pickPull(list []pullNode, q PullQuery) (Pull, bool) {
	list = slices.DeleteFunc(slices.Clone(list), func(n pullNode) bool {
		if n.Number == 0 || n.OtherOrigin {
			return true
		}
		return q.Branch == "" && !HasTicket(n.Title, q.Text) && !HasTicket(n.Head, q.Text)
	})
	if len(list) == 0 {
		return Pull{}, false
	}
	rank := map[string]int{"OPEN": 0, "MERGED": 1, "CLOSED": 2}
	slices.SortStableFunc(list, func(a, b pullNode) int {
		if d := rank[a.State] - rank[b.State]; d != 0 {
			return d
		}
		return b.Merged.Compare(a.Merged)
	})
	n := list[0]
	return Pull{Number: n.Number, Title: n.Title, URL: n.URL, State: strings.ToLower(n.State), Draft: n.Draft, Base: n.Base, Head: n.Head, Merged: n.Merged,
		Review: map[string]string{"APPROVED": "approved", "CHANGES_REQUESTED": "changes", "REVIEW_REQUIRED": "required"}[n.Review]}, true
}

// HasTicket reports whether text names a ticket, so APP-1 isn't found in APP-12.
func HasTicket(text, key string) bool {
	return key != "" && regexp.MustCompile(`(?i)(^|[^a-z0-9])`+regexp.QuoteMeta(key)+`($|[^0-9])`).MatchString(text)
}

func recode(from, to any) error {
	b, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, to)
}
