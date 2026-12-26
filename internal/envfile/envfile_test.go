package envfile

import "testing"

func TestIs(t *testing.T) {
	for name, want := range map[string]bool{
		".env": true, "apps/web/.env.local": true, ".env.production": true, "config/blue/.env.dev": true, ".envrc": true, "prod.env": true,
		".env.example": false, ".env.sample": false, ".env.local.template": false, ".env.dist": false,
		"env.ts": false, "src/environment.go": false, ".environment": false,
	} {
		if Is(name) != want {
			t.Errorf("Is(%q) = %v", name, !want)
		}
	}
}

func TestMask(t *testing.T) {
	in := "# Settings\nAPI_KEY=abc123\nexport URL = \"https://x\" # note\n# OLD_KEY=zzz\nEMPTY=\n\nCERT=\"-----BEGIN\nMIIabc\n-----END\"\r"
	want := "# Settings\nAPI_KEY=(hidden)\nexport URL = (hidden)\n# OLD_KEY=(hidden)\nEMPTY=\n\nCERT=(hidden)\n(hidden)\n(hidden)"
	if got := Mask(in); got != want {
		t.Errorf("got:\n%s", got)
	}
	if got := MaskIn("src/a.ts", "const a = 1"); got != "const a = 1" {
		t.Errorf("other files stay as they are: %q", got)
	}
}
