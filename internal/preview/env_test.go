package preview

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestExampleEnv(t *testing.T) {
	dir := t.TempDir()
	if v, name := ExampleEnv(dir); v != nil || name != "" {
		t.Errorf("no files: %v %q", v, name)
	}
	t.Setenv("VTR_TEST_SET", "mine")
	write(t, filepath.Join(dir, ".env.example"), `# settings
API_KEY=abc # a comment
export URL="https://example.com/#top"
EMPTY=
NOTE=# only a comment
VTR_TEST_SET=theirs
NODE_OPTIONS=--inspect
FULL=${URL}/x
`, 0o644)
	v, name := ExampleEnv(dir)
	if want := map[string]string{"API_KEY": "abc", "URL": "https://example.com/#top"}; !reflect.DeepEqual(v, want) || name != ".env.example" {
		t.Errorf("example: %v %q", v, name)
	}
	write(t, filepath.Join(dir, ".env"), "API_KEY=own\nREAL=secret\n", 0o644)
	got := previewEnv(dir, map[string]string{"URL": "https://mine", "PATH": "/x", "bad name": "x"})
	if want := map[string]string{"API_KEY": "abc", "URL": "https://mine"}; !reflect.DeepEqual(got, want) {
		t.Errorf("only the example and the user's own values count, got %v", got)
	}
}
