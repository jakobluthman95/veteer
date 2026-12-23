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
	t.Setenv("DGM_TEST_SET", "mine")
	write(t, filepath.Join(dir, ".env.example"), `# settings
API_KEY=abc # a comment
export URL="https://example.com/#top"
EMPTY=
NOTE=# only a comment
DGM_TEST_SET=theirs
FROM_FILE=example
FULL=${URL}/x
`, 0o644)
	write(t, filepath.Join(dir, ".env.development"), "FROM_FILE=real\n", 0o644)
	v, name := ExampleEnv(dir)
	if want := map[string]string{"API_KEY": "abc", "URL": "https://example.com/#top"}; !reflect.DeepEqual(v, want) || name != ".env.example" {
		t.Errorf("example: %v %q", v, name)
	}
	write(t, filepath.Join(dir, ".env"), "API_KEY=own\n", 0o644)
	if v, _ := ExampleEnv(dir); v != nil {
		t.Errorf("the app has its own .env, but got %v", v)
	}
}
