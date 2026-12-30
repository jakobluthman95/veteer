package review

import (
	"os"
	"testing"
)

// TestMain keeps the tests out of the real settings folder.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "vtr-review-")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
