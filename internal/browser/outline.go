package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	outlineMax = 20000
	nameMax    = 300
)

type axValue struct {
	Value any `json:"value"`
}

type axNode struct {
	ID       string   `json:"nodeId"`
	Ignored  bool     `json:"ignored"`
	Role     axValue  `json:"role"`
	Name     axValue  `json:"name"`
	Value    axValue  `json:"value"`
	Children []string `json:"childIds"`
	Node     int      `json:"backendDOMNodeId"`
	Props    []struct {
		Name  string  `json:"name"`
		Value axValue `json:"value"`
	} `json:"properties"`
}

func (v axValue) text() string {
	if v.Value == nil {
		return ""
	}
	s := strings.Join(strings.Fields(fmt.Sprint(v.Value)), " ")
	if r := []rune(s); len(r) > nameMax {
		s = string(r[:nameMax]) + "…"
	}
	return s
}

// Outline is the page as a screen reader knows it: a line for each part, with
// a number to use it by. With ref it's only that part. More says that the
// rest was left out.
func (p *Page) Outline(ctx context.Context, ref int) (text string, more bool, err error) {
	var tree struct {
		Nodes []axNode `json:"nodes"`
	}
	if err := p.call(ctx, "Accessibility.getFullAXTree", nil, &tree); err != nil {
		return "", false, err
	}
	byID := map[string]*axNode{}
	var from *axNode
	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		byID[n.ID] = n
		if (ref == 0 && i == 0) || (ref != 0 && n.Node == ref && from == nil) {
			from = n
		}
	}
	if from == nil {
		return "", false, errGone
	}
	text, more = outline(from, byID)
	return text, more, nil
}

func outline(from *axNode, byID map[string]*axNode) (string, bool) {
	var b strings.Builder
	more := false
	var walk func(n *axNode, depth int, above string)
	walk = func(n *axNode, depth int, above string) {
		if more {
			return
		}
		role, name := n.Role.text(), n.Name.text()
		switch {
		case role == "InlineTextBox" || role == "LineBreak" || role == "ListMarker":
			return
		case role == "StaticText":
			if name == "" || strings.Contains(above, name) {
				return
			}
			role = "text"
		}
		shown := !n.Ignored && role != "RootWebArea" && role != "" && ((role != "generic" && role != "none") || name != "")
		if shown {
			line := strings.Repeat("  ", depth) + role
			if name != "" {
				line += fmt.Sprintf(" %q", name)
			}
			if v := n.Value.text(); v != "" && v != name {
				line += fmt.Sprintf(" value=%q", v)
			}
			for _, p := range n.Props {
				v := p.Value.text()
				switch p.Name {
				case "disabled", "focused", "required", "readonly", "modal":
					if v == "true" {
						line += " " + p.Name
					}
				case "checked", "pressed", "expanded", "selected", "invalid", "level":
					if v != "" && (v != "false" || p.Name == "checked" || p.Name == "expanded") {
						line += " " + p.Name + "=" + v
					}
				}
			}
			if n.Node != 0 {
				line += fmt.Sprintf(" [%d]", n.Node)
			}
			if b.Len()+len(line) > outlineMax {
				more = true
				return
			}
			b.WriteString(line + "\n")
			depth++
			above = name
		}
		for _, id := range n.Children {
			if c := byID[id]; c != nil {
				walk(c, depth, above)
			}
		}
	}
	walk(from, 0, "")
	return b.String(), more
}

var errGone = errors.New("that part isn't on the page any more; look at the page again for the current numbers")

// on runs a function with the element as this.
func (p *Page) on(ctx context.Context, ref int, fn string, out any, args ...any) error {
	var o struct {
		Object struct {
			ID string `json:"objectId"`
		} `json:"object"`
	}
	if err := p.call(ctx, "DOM.resolveNode", map[string]any{"backendNodeId": ref}, &o); err != nil || o.Object.ID == "" {
		return errGone
	}
	list := make([]map[string]any, len(args))
	for i, a := range args {
		list[i] = map[string]any{"value": a}
	}
	var res struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := p.call(ctx, "Runtime.callFunctionOn", map[string]any{"objectId": o.Object.ID, "functionDeclaration": fn, "arguments": list, "returnByValue": true, "awaitPromise": true}, &res); err != nil {
		return err
	}
	if res.Exception != nil {
		return errors.New(res.Exception.Text)
	}
	if out == nil || len(res.Result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(res.Result.Value, out)
}
