package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/browser"
	"github.com/jakobluthman95/dogumentor/internal/review"
)

func TestSendPageComments(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	s := &BrowserService{reviews: newReviewService(dir)}
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	c := PageComment{Text: " Make this green ", Picture: "data:image/png;base64," + base64.StdEncoding.EncodeToString(pic.Bytes()),
		Place: review.Place{URL: "http://localhost:3000/a", Elements: []browser.Element{{Tag: "button"}}}}

	broken := c
	broken.Picture = "data:image/png;base64,!"
	for name, bad := range map[string]PageSend{
		"nothing":          {},
		"an empty one":     {Comments: []PageComment{{Text: " "}}},
		"no project":       {Comments: []PageComment{c}, Target: targetStart + "gemini", Root: dir},
		"a broken picture": {Comments: []PageComment{c, broken}},
	} {
		if _, err := s.Send(bad); err == nil {
			t.Errorf("%s was sent", name)
		}
	}
	if left, _ := review.List(dir); len(left) != 0 {
		t.Fatalf("%d requests are left after failing", len(left))
	}

	if _, err := s.Send(PageSend{Comments: []PageComment{c}}); err != nil {
		t.Fatal(err)
	}
	all, _ := review.List(dir)
	if len(all) != 1 || all[0].Kind != review.Page || all[0].Title != "Comments on localhost:3000" || review.Waiting(dir, nil) != 1 {
		t.Fatalf("got %+v", all)
	}
	got := all[0].Comments[0]
	if got.Body != "Make this green" || len(got.Attachments) != 1 || !strings.HasSuffix(got.Attachments[0].Path, ".png") {
		t.Fatalf("got %+v", got)
	}
	if b, err := os.ReadFile(got.Attachments[0].Path); err != nil || !bytes.Equal(b, pic.Bytes()) {
		t.Errorf("the picture changed: %v", err)
	}
}
