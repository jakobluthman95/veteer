package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// PastedFile is a file the user pasted or dropped on a terminal.
type PastedFile struct {
	Path  string `json:"path"`
	Image bool   `json:"image"`
}

// keepPasted is how long a pasted picture stays, for an agent to read it.
const keepPasted = 7 * 24 * time.Hour

// Pasted gives the files that were just pasted, or dropped from another app.
// A picture that isn't a file yet is saved as one.
func (s *TerminalService) Pasted(drop bool) ([]PastedFile, error) {
	board := copied
	if drop {
		board = dragged
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return pastedFrom(board, filepath.Join(cache, "dogumentor", "pasted"))
}

func pastedFrom(board, dir string) ([]PastedFile, error) {
	paths, png := clipboardFiles(board)
	out := []PastedFile{}
	for _, p := range paths {
		out = append(out, PastedFile{Path: p, Image: isPicture(p)})
	}
	if len(out) > 0 || len(png) == 0 {
		return out, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	dropOldPictures(dir)
	f, err := os.CreateTemp(dir, "image-"+time.Now().Format("20060102-150405")+"-*.png")
	if err != nil {
		return nil, err
	}
	_, err = f.Write(png)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	return append(out, PastedFile{Path: f.Name(), Image: true}), nil
}

func isPicture(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".heic", ".tiff", ".bmp", ".svg":
		return true
	}
	return false
}

func dropOldPictures(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, "image-*.png"))
	for _, p := range old {
		if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > keepPasted {
			os.Remove(p)
		}
	}
}
