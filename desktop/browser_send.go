package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/review"
)

const maxPageComments = 30

// PageComment is a comment on a part of the page, with its picture as a data URL.
type PageComment struct {
	Text    string       `json:"text"`
	Picture string       `json:"picture"`
	Place   review.Place `json:"place"`
}

// PageSend is what to give to which agent: a target from ReviewService, or
// "start:" and an agent's ID for a new one in the project at Root.
type PageSend struct {
	Comments []PageComment `json:"comments"`
	Note     string        `json:"note"`
	Target   string        `json:"target"`
	Root     string        `json:"root"`
}

// PageSent says how the comments travel, and in which terminal they went.
type PageSent struct {
	Note     string `json:"note"`
	Terminal string `json:"terminal"`
}

func (r *PageSend) check() error {
	switch {
	case len(r.Comments) == 0:
		return errors.New("add a comment first")
	case len(r.Comments) > maxPageComments:
		return fmt.Errorf("send at most %d comments at once", maxPageComments)
	case slices.ContainsFunc(r.Comments, func(c PageComment) bool { return strings.TrimSpace(c.Text) == "" }):
		return errors.New("a comment is empty")
	}
	if id, ok := strings.CutPrefix(r.Target, targetStart); ok {
		if !slices.Contains(listedRepos(), r.Root) {
			return errors.New("pick a project")
		}
		return startable(id)
	}
	return nil
}

// Send gives comments on web pages to an agent.
func (s *BrowserService) Send(r PageSend) (*PageSent, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	dir := s.reviews.dir
	rev := &review.Review{ID: review.NewID(), Kind: review.Page, Origin: review.FromApp, Title: pageTitle(r.Comments), Note: strings.TrimSpace(r.Note), Created: time.Now()}
	sent, err := s.send(dir, rev, &r)
	if err != nil {
		_ = review.Delete(dir, rev.ID)
	}
	return sent, err
}

func (s *BrowserService) send(dir string, rev *review.Review, r *PageSend) (*PageSent, error) {
	for i, c := range r.Comments {
		c.Place.URL = review.PageAddress(c.Place.URL)
		out := review.Comment{ID: review.NewID(), Body: strings.TrimSpace(c.Text), Place: &c.Place}
		if c.Picture != "" {
			name, b, err := smallPicture(c.Picture)
			if err != nil {
				return nil, err
			}
			a, err := review.SaveAttachment(dir, rev.ID, fmt.Sprintf("comment-%d%s", i+1, name), b)
			if err != nil {
				return nil, err
			}
			out.Attachments = []review.Attachment{a}
		}
		rev.Comments = append(rev.Comments, out)
	}
	if err := review.Save(dir, rev); err != nil {
		return nil, err
	}
	if agent, ok := strings.CutPrefix(r.Target, targetStart); ok {
		res, id, err := s.reviews.submitToNew(rev.ID, agent, r.Root)
		if err != nil {
			return nil, err
		}
		return &PageSent{Note: res.Note, Terminal: id}, nil
	}
	res, err := s.reviews.Submit(rev.ID, review.Changes, "", r.Target)
	if err != nil {
		return nil, err
	}
	out := &PageSent{Note: res.Note}
	if id, ok := strings.CutPrefix(res.Review.Target, review.TargetTerm); ok {
		out.Terminal = id
	}
	return out, nil
}

func pageTitle(comments []PageComment) string {
	if u, err := url.Parse(comments[0].Place.URL); err == nil && u.Host != "" {
		return "Comments on " + u.Host
	}
	return "Comments on a web page"
}

// smallPicture reads a PNG from a data URL. One that's too big to attach
// becomes a JPEG.
func smallPicture(data string) (ext string, b []byte, err error) {
	_, data, _ = strings.Cut(data, ",")
	if b, err = base64.StdEncoding.DecodeString(data); err != nil {
		return "", nil, errors.New("couldn't read the picture")
	}
	if len(b) <= review.MaxImageBytes {
		return ".png", b, nil
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return "", nil, errors.New("couldn't read the picture")
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 80}); err != nil {
		return "", nil, err
	}
	return ".jpg", out.Bytes(), nil
}

// ProjectOf finds the listed project the files of a page are in, or gives "".
func (s *BrowserService) ProjectOf(files []string) string {
	best := ""
	for _, root := range listedRepos() {
		for _, f := range files {
			if rel, err := filepath.Rel(root, f); err == nil && filepath.IsAbs(f) && filepath.IsLocal(rel) && len(root) > len(best) {
				best = root
			}
		}
	}
	return best
}
