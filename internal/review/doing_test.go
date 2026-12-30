package review

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestStepsFromHooks(t *testing.T) {
	for _, c := range []struct {
		name, agent, raw string
		want             *Doing
	}{
		{"part of a file", "claude-code", `{"hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{"file_path":"/r/a.go","offset":2,"limit":3},"tool_response":{"type":"text","file":{"filePath":"/r/a.go","numLines":3,"startLine":2,"totalLines":7}}}`,
			&Doing{Kind: DoingRead, File: "/r/a.go", Line: 2, EndLine: 4}},
		{"a whole file", "claude-code", `{"hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{"file_path":"/r/a.go"},"tool_response":{"type":"text","file":{"numLines":7,"startLine":1,"totalLines":7}}}`,
			&Doing{Kind: DoingRead, File: "/r/a.go"}},
		{"an edit", "claude-code", `{"hook_event_name":"PostToolUse","tool_name":"Edit","tool_input":{"file_path":"/r/a.go"},"tool_response":{"structuredPatch":[{"oldStart":1,"oldLines":6,"newStart":1,"newLines":7,"lines":[" one"," two"," three","-four","+FOUR","+4"," five"," six"]}]}}`,
			&Doing{Kind: DoingEdit, File: "/r/a.go", Line: 4, EndLine: 5}},
		{"removed lines", "claude-code", `{"hook_event_name":"PostToolUse","tool_name":"Edit","tool_input":{"file_path":"/r/a.go"},"tool_response":{"structuredPatch":[{"newStart":8,"lines":[" x","-y","-z"," w"]}]}}`,
			&Doing{Kind: DoingEdit, File: "/r/a.go", Line: 9, EndLine: 9}},
		{"a new file", "claude-code", `{"hook_event_name":"PostToolUse","tool_name":"Write","tool_input":{"file_path":"/r/b.go"},"tool_response":{"type":"create","structuredPatch":[]}}`,
			&Doing{Kind: DoingEdit, File: "/r/b.go"}},
		{"a command", "claude-code", `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"go test ./...","description":"Run the tests"}}`,
			&Doing{Kind: DoingRun, Text: "Run the tests"}},
		{"a command without a description", "claude-code", `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"go\n test"}}`,
			&Doing{Kind: DoingRun, Text: "go test"}},
		{"a subagent", "claude-code", `{"hook_event_name":"PostToolUse","agent_id":"x","tool_name":"Read","tool_input":{"file_path":"/r/a.go"}}`, nil},
		{"not a tool", "claude-code", `{"hook_event_name":"Stop"}`, nil},

		{"part of a file", "omp", `{"cwd":"/r","tool":"read","details":{"source":{"type":"path","value":"/r/a.go"},"startLine":10,"lines":5}}`,
			&Doing{Kind: DoingRead, File: "/r/a.go", Line: 10, EndLine: 14}},
		{"a page", "omp", `{"cwd":"/r","tool":"read","details":{"source":{"type":"url","value":"https://example.com"}}}`, nil},
		{"an edit", "omp", `{"cwd":"/r","tool":"edit","details":{"path":"src/a.go","firstChangedLine":3}}`,
			&Doing{Kind: DoingEdit, File: "/r/src/a.go", Line: 3, EndLine: 3}},
		{"a write that calls a tool", "omp", `{"cwd":"/r","tool":"write","details":{}}`, nil},
		{"a command", "omp", `{"cwd":"/r","tool":"bash","args":{"command":"make"}}`, &Doing{Kind: DoingRun, Text: "make"}},
		{"its state", "omp", `{"cwd":"/r","state":"working"}`, nil},
	} {
		var raw map[string]any
		if err := json.Unmarshal([]byte(c.raw), &raw); err != nil {
			t.Fatal(c.name, err)
		}
		if got := adapters[c.agent].doing(raw); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s, %s: %+v, want %+v", c.agent, c.name, got, c.want)
		}
	}
	if d := doingText(DoingRun, strings.Repeat("é", 500)); len([]rune(d.Text)) != maxDoing+1 {
		t.Error("a long command isn't cut:", len([]rune(d.Text)))
	}
}
