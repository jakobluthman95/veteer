package codereview

import (
	"testing"
	"time"
)

func TestPickPull(t *testing.T) {
	early, late := time.Unix(100, 0), time.Unix(200, 0)
	list := []pullNode{
		{Number: 9, State: "OPEN", Head: "app-1-fix", OtherOrigin: true},
		{Number: 1, State: "CLOSED", Head: "app-1-fix"},
		{Number: 2, State: "MERGED", Head: "app-1-fix", Merged: early, Base: "main"},
		{Number: 3, State: "MERGED", Head: "app-1-fix", Merged: late, Base: "staging"},
	}
	q := PullQuery{Branch: "app-1-fix"}
	if p, ok := pickPull(list, q); !ok || p.Number != 3 || p.State != "merged" || p.Base != "staging" {
		t.Errorf("merged last: %+v", p)
	}
	list = append(list, pullNode{Number: 4, State: "OPEN", Review: "CHANGES_REQUESTED"})
	if p, _ := pickPull(list, q); p.Number != 4 || p.Review != "changes" {
		t.Errorf("open comes first: %+v", p)
	}
	byText := []pullNode{{Number: 5, State: "OPEN", Title: "APP-12 something"}, {Number: 6, State: "OPEN", Title: "Mentions it in the text"}, {Number: 7, State: "OPEN", Head: "fix/app-1"}}
	if p, _ := pickPull(byText, PullQuery{Text: "APP-1"}); p.Number != 7 {
		t.Errorf("by ticket: %+v", p)
	}
	if _, ok := pickPull(nil, q); ok {
		t.Error("found one in nothing")
	}
}
