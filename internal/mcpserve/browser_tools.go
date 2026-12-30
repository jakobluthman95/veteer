package mcpserve

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jakobluthman95/dogumentor/internal/browse"
)

type BrowserOpenIn struct {
	Address   string `json:"address" jsonschema:"the page to open, such as localhost:3000/cart or a port"`
	NoPicture bool   `json:"no_picture,omitempty" jsonschema:"skip the picture of the page"`
}

type BrowserLookIn struct {
	Ref       int  `json:"ref,omitempty" jsonschema:"only this part of the page, by the number in brackets; leave out for the whole page"`
	NoPicture bool `json:"no_picture,omitempty" jsonschema:"skip the picture of the page"`
}

type BrowserActIn struct {
	Action  string   `json:"action" jsonschema:"click, hover, type, press, scroll, back, forward or reload"`
	Ref     int      `json:"ref,omitempty" jsonschema:"for click, hover and type: the part of the page, by its number in brackets"`
	X       *float64 `json:"x,omitempty" jsonschema:"for click, hover and scroll, instead of ref: a place in the picture, in pixels from the left"`
	Y       *float64 `json:"y,omitempty" jsonschema:"with x: pixels from the top"`
	Text    string   `json:"text,omitempty" jsonschema:"for type: replaces what's in the field; for a list, the option to choose"`
	Enter   bool     `json:"enter,omitempty" jsonschema:"for type: press Enter afterwards"`
	Key     string   `json:"key,omitempty" jsonschema:"for press: a character, or a key such as Enter, Escape, ArrowDown or Shift+Tab"`
	By      float64  `json:"by,omitempty" jsonschema:"for scroll: pixels down, or up when negative (default: most of a view)"`
	Picture bool     `json:"picture,omitempty" jsonschema:"also return a picture of the page"`
}

func (s *Server) registerBrowserTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "browser_open",
		Description: "Open a page in the browser inside the Dogumentor app, where the user can watch. Use it to look at a project's " +
			"running dev server or try a change. Returns the page as text with a ref for each part, errors from the console, and a " +
			"picture. Addresses on this computer open at once; for any other site the app first asks the user.",
	}, learn(s, s.browserOpen))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "browser_look",
		Description: "Look at the page that's open in the browser inside the Dogumentor app, which may be one the user opened: its " +
			"text and controls with a ref for each, errors from the console, and a picture.",
	}, learn(s, s.browserLook))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "browser_act",
		Description: "Use the page in the browser inside the Dogumentor app: click, hover, type in a field or choose from a list, " +
			"press a key, scroll, go back or forward, or reload. Refs come from the latest browser result. Returns the page " +
			"afterwards as text; ask for a picture when looks matter.",
	}, learn(s, s.browserAct))
}

func (s *Server) browse(in browse.Request) (*mcp.CallToolResult, any, error) {
	if in.Agent = s.info().Client; in.Agent == "" {
		in.Agent = "An agent"
	}
	out, err := browse.Ask(s.dir, in)
	if err != nil {
		return nil, nil, err
	}
	if n := s.note(); n != "" {
		out.Notes = append(out.Notes, n)
	}
	res := &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: out.Text()}}}
	if len(out.Picture) > 0 {
		res.Content = append(res.Content, &mcp.ImageContent{Data: out.Picture, MIMEType: "image/jpeg"})
	}
	return res, nil, nil
}

func (s *Server) browserOpen(_ context.Context, _ *mcp.CallToolRequest, in BrowserOpenIn) (*mcp.CallToolResult, any, error) {
	return s.browse(browse.Request{Do: browse.Open, Address: in.Address, Picture: !in.NoPicture})
}

func (s *Server) browserLook(_ context.Context, _ *mcp.CallToolRequest, in BrowserLookIn) (*mcp.CallToolResult, any, error) {
	return s.browse(browse.Request{Do: browse.Look, Ref: in.Ref, Picture: !in.NoPicture})
}

func (s *Server) browserAct(_ context.Context, _ *mcp.CallToolRequest, in BrowserActIn) (*mcp.CallToolResult, any, error) {
	return s.browse(browse.Request{Do: in.Action, Ref: in.Ref, X: in.X, Y: in.Y, Text: in.Text, Enter: in.Enter, Key: in.Key, By: in.By, Picture: in.Picture})
}
