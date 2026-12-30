//go:build darwin && !purego

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// fill puts something on a clipboard of the test's own, never the user's.
func fill(t *testing.T, script string) string {
	t.Helper()
	board := "dgm-test-" + filepath.Base(t.TempDir()) + t.Name()
	js := `ObjC.import("AppKit"); const b = $.NSPasteboard.pasteboardWithName("` + board + `"); b.clearContents; ` + script
	if out, err := exec.Command("/usr/bin/osascript", "-l", "JavaScript", "-e", js).CombinedOutput(); err != nil {
		t.Skipf("no clipboard here: %v %s", err, out)
	}
	return board
}

func TestPastedFilesKeepTheirPath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "my plan.pdf")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	board := fill(t, `b.writeObjects($([$.NSURL.fileURLWithPath("`+file+`")]))`)
	got, err := pastedFrom(board, filepath.Join(dir, "pasted"))
	if err != nil || len(got) != 1 || filepath.Base(got[0].Path) != "my plan.pdf" || got[0].Image {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pasted")); !os.IsNotExist(err) {
		t.Error("a file that already exists was copied")
	}
}

func TestAPastedPictureBecomesAFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pasted")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old, other := filepath.Join(dir, "image-old.png"), filepath.Join(dir, "notes.txt")
	for _, p := range []string{old, other} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		past := time.Now().Add(-2 * keepPasted)
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatal(err)
		}
	}
	board := fill(t, `const i = $.NSImage.imageNamed("NSApplicationIcon") || $.NSImage.imageNamed("NSFolder"); b.setDataForType(i.TIFFRepresentation, "public.tiff")`)
	got, err := pastedFrom(board, dir)
	if err != nil || len(got) != 1 || !got[0].Image {
		t.Fatalf("got %v, %v", got, err)
	}
	b, err := os.ReadFile(got[0].Path)
	if err != nil || !bytes.HasPrefix(b, []byte("\x89PNG")) {
		t.Errorf("not a PNG: %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("an old picture was kept")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("a file that isn't ours was removed")
	}
}

func TestPastedTextIsNoFile(t *testing.T) {
	board := fill(t, `b.setStringForType("hello", "public.utf8-plain-text")`)
	if got, err := pastedFrom(board, t.TempDir()); err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}
