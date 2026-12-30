package main

import (
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/terminal"
)

const itermPlist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Default Bookmark Guid</key><string>two</string>
<key>New Bookmarks</key><array>
<dict><key>Name</key><string>Plain</string><key>Guid</key><string>one</string>
 <key>Background Color</key><dict><key>Red Component</key><real>1</real><key>Green Component</key><real>0.5</real><key>Blue Component</key><real>0</real></dict>
 <key>Background Color (Dark)</key><dict><key>Red Component</key><real>0</real><key>Green Component</key><real>0</real><key>Blue Component</key><real>0</real></dict>
 <key>Normal Font</key><string>Monaco 14</string><key>Cursor Type</key><integer>1</integer>
 <key>Unlimited Scrollback</key><true/><key>Transparency</key><real>0.2</real></dict>
<dict><key>Name</key><string>Two modes</string><key>Guid</key><string>two</string>
 <key>Use Separate Colors for Light and Dark Mode</key><true/>
 <key>Background Color (Light)</key><dict><key>Red Component</key><real>1</real><key>Green Component</key><real>1</real><key>Blue Component</key><real>1</real></dict>
 <key>Background Color (Dark)</key><dict><key>Red Component</key><real>0</real><key>Green Component</key><real>0</real><key>Blue Component</key><real>0</real></dict>
 <key>Option Key Sends</key><integer>2</integer></dict>
</array></dict></plist>`

func TestReadingITermProfiles(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only on macOS")
	}
	looks := readLooks(itermDomain, []byte(itermPlist))
	if len(looks) != 2 {
		t.Fatalf("got %d looks", len(looks))
	}
	a, b := looks[0], looks[1]
	if a.Light.Background != "#ff8000" || a.Dark.Background != "#ff8000" {
		t.Errorf("one set of colors: %q %q", a.Light.Background, a.Dark.Background)
	}
	if a.Font != "Monaco" || a.FontSize != 14 || a.Cursor != "bar" || a.Scrollback != 100000 {
		t.Errorf("got %+v", a)
	}
	if !slices.Equal(a.Skipped, []string{"see-through background"}) {
		t.Errorf("skipped %v", a.Skipped)
	}
	if b.Light.Background != "#ffffff" || b.Dark.Background != "#000000" || !b.OptionIsMeta || b.Cursor != "block" {
		t.Errorf("got %+v", b)
	}
	if p := terminal.Preferred(looks); p == nil || p.ID != "iterm:two" {
		t.Errorf("preferred %+v", p)
	}
}

func TestReadingTerminalProfiles(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only on macOS")
	}
	looks := readLooks(terminalDomain, []byte(`<plist version="1.0"><dict><key>Default Window Settings</key><string>Basic</string>
<key>Window Settings</key><dict><key>Basic</key><dict><key>CursorType</key><integer>2</integer></dict></dict></dict></plist>`))
	if len(looks) != 1 || !looks[0].IsDefault || looks[0].Cursor != "bar" || looks[0].Font != "ui-monospace" || len(looks[0].Dark.ANSI) != 16 {
		t.Fatalf("got %+v", looks)
	}
	if looks[0].Light.Background == looks[0].Dark.Background {
		t.Error("a profile without colors follows light and dark")
	}
	if got := readLooks(terminalDomain, []byte("nonsense")); got != nil {
		t.Errorf("got %v", got)
	}
}

func TestTheLookIsCopiedOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	installed := []terminal.Look{{ID: "a"}, {ID: "b", IsDefault: true, FontSize: 12}}
	s := newTerminalService(nil)
	s.looks = func() []terminal.Look { return installed }
	o, err := s.Options()
	if err != nil || o.Look == nil || o.Look.ID != "b" {
		t.Fatalf("got %+v %v", o.Look, err)
	}
	installed = []terminal.Look{{ID: "b", IsDefault: true, FontSize: 20}}
	if o, _ = s.Options(); o.Look.FontSize != 12 {
		t.Error("the look changed by itself")
	}
	if o, _ = s.UseLook("b"); o.Look.FontSize != 20 {
		t.Error("the look wasn't copied again")
	}
	if _, err = s.UseLook("a"); err == nil {
		t.Error("used a look that's gone")
	}
	if o, _ = s.UseLook(""); o.Look != nil {
		t.Error("the theme wasn't used")
	}
	if o, _ = s.Options(); o.Look != nil {
		t.Error("the choice was forgotten")
	}
	if _, err = s.SetShell("/not/a/shell"); err == nil {
		t.Error("accepted a shell that isn't there")
	}
}

func TestOutputWaitsForDrawing(t *testing.T) {
	w := newWindow(10)
	if !w.take(12) {
		t.Fatal("closed")
	}
	took := make(chan bool)
	go func() { took <- w.take(1) }()
	select {
	case <-took:
		t.Fatal("didn't wait")
	case <-time.After(50 * time.Millisecond):
	}
	w.give(12)
	if !<-took {
		t.Fatal("closed")
	}
	w.take(20)
	go func() { took <- w.take(1) }()
	w.close()
	if <-took {
		t.Fatal("went on after closing")
	}
}
