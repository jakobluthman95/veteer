package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOldCommandStartsVtr(t *testing.T) {
	dir := t.TempDir()
	vtr, old := filepath.Join(dir, "vtr"), filepath.Join(dir, "dgm")
	_ = os.WriteFile(vtr, []byte("new"), 0o755)
	linkOldCommand(vtr)
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatal("dgm shouldn't be added when it wasn't there")
	}
	_ = os.WriteFile(old, []byte("old"), 0o755)
	linkOldCommand(vtr)
	if b, _ := os.ReadFile(old); string(b) != "new" {
		t.Fatalf("dgm = %q", b)
	}
}
