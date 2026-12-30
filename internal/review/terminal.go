package review

import (
	"bytes"
	"encoding/json"
	"os"
	"time"
)

// TerminalReport tells the app what an agent in one of its terminals does.
// PID is the hook's process: the app finds the terminal it belongs to.
type TerminalReport struct {
	PID     int    `json:"pid"`
	Agent   string `json:"agent"`
	Session string `json:"session"`
	State   string `json:"state"`
	// Doing is the step the agent takes, if the hook was about one, and At
	// when: hooks that don't hold up the agent can arrive out of order.
	Doing *Doing    `json:"doing,omitempty"`
	At    time.Time `json:"at,omitzero"`
}

// InTerminal reports whether this runs in one of Dogumentor's terminals.
func InTerminal() bool { return os.Getenv("TERM_PROGRAM") == "Dogumentor" }

// Finished tells the app that an agent review has its verdict. PID is a
// process the agent started: the app finds the terminal it belongs to.
type Finished struct {
	PID int    `json:"pid"`
	ID  string `json:"id"`
}

// TellFinished never starts the app: it finds the verdict when it opens.
func TellFinished(dir, id string) error {
	return tell(dir, "/agent-reviews/finished", Finished{PID: os.Getpid(), ID: id})
}

// tellTerminal never starts the app: a report is only about its terminals.
func tellTerminal(dir string, r TerminalReport) error {
	r.PID = os.Getpid()
	return tell(dir, "/terminals", r)
}

func tell(dir, path string, in any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	resp, err := socketClient(dir, 3*time.Second).Post("http://dogumentor"+path, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
