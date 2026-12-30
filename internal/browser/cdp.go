// Package browser runs a Chromium browser in the background and controls it
// over the DevTools protocol, so the app can show a page and work with it.
package browser

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
)

// ErrClosed means that the browser has quit.
var ErrClosed = errors.New("the browser has closed")

type message struct {
	ID      int             `json:"id,omitempty"`
	Session string          `json:"sessionId,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// conn speaks the DevTools protocol over a pipe, so that no other program on
// the computer can connect to the browser.
type conn struct {
	w io.Writer

	mu     sync.Mutex
	next   int
	wait   map[int]chan message
	on     map[string]func(json.RawMessage)
	queue  []message
	more   *sync.Cond
	closed bool
	done   chan struct{}
}

func newConn(r io.Reader, w io.Writer) *conn {
	c := &conn{w: w, wait: map[int]chan message{}, on: map[string]func(json.RawMessage){}, done: make(chan struct{})}
	c.more = sync.NewCond(&c.mu)
	go c.read(r)
	go c.dispatch()
	return c
}

func (c *conn) read(r io.Reader) {
	br := bufio.NewReaderSize(r, 1<<20)
	for {
		b, err := br.ReadBytes(0)
		if err != nil {
			break
		}
		var m message
		if json.Unmarshal(b[:len(b)-1], &m) != nil {
			continue
		}
		c.mu.Lock()
		if m.ID != 0 {
			if ch := c.wait[m.ID]; ch != nil {
				ch <- m
				delete(c.wait, m.ID)
			}
		} else if c.on[m.Session+m.Method] != nil {
			c.queue = append(c.queue, m)
			c.more.Signal()
		}
		c.mu.Unlock()
	}
	c.mu.Lock()
	c.closed = true
	close(c.done)
	c.more.Broadcast()
	c.mu.Unlock()
}

// dispatch runs the event handlers one at a time, apart from reading, so a
// handler can make calls itself.
func (c *conn) dispatch() {
	for {
		c.mu.Lock()
		for len(c.queue) == 0 && !c.closed {
			c.more.Wait()
		}
		if len(c.queue) == 0 {
			c.mu.Unlock()
			return
		}
		m := c.queue[0]
		c.queue = c.queue[1:]
		fn := c.on[m.Session+m.Method]
		c.mu.Unlock()
		if fn != nil {
			fn(m.Params)
		}
	}
}

func (c *conn) handle(session, method string, fn func(json.RawMessage)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if fn == nil {
		delete(c.on, session+method)
	} else {
		c.on[session+method] = fn
	}
}

func (c *conn) send(session, method string, params any, ch chan message) (int, error) {
	p, err := json.Marshal(params)
	if err != nil {
		return 0, err
	}
	if params == nil {
		p = []byte("{}")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0, ErrClosed
	}
	c.next++
	b, err := json.Marshal(message{ID: c.next, Session: session, Method: method, Params: p})
	if err != nil {
		return 0, err
	}
	if ch != nil {
		c.wait[c.next] = ch
	}
	_, err = c.w.Write(append(b, 0))
	return c.next, err
}

// call sends a command and waits for the answer, which goes into out.
func (c *conn) call(ctx context.Context, session, method string, params, out any) error {
	ch := make(chan message, 1)
	id, err := c.send(session, method, params, ch)
	if err != nil {
		return err
	}
	select {
	case m := <-ch:
		if m.Error != nil {
			return errors.New(m.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Result, out)
	case <-c.done:
		return ErrClosed
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.wait, id)
		c.mu.Unlock()
		return ctx.Err()
	}
}
