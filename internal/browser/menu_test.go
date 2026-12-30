package browser

import (
	"testing"
	"time"
)

func TestRightClick(t *testing.T) {
	p := openTest(t)
	set := func(js string) {
		if err := p.Eval(t.Context(), "void ("+js+")", nil); err != nil {
			t.Fatal(err)
		}
	}
	set(`document.querySelector('#top').innerHTML = '<a href="/there" style="display:block;height:100px">There</a>'`)
	s, err := p.RightClick(t.Context(), 10, 10)
	if err != nil || s.Own || s.Link == "" || s.Editable {
		t.Errorf("a link: %+v, %v", s, err)
	}
	set(`addEventListener('contextmenu', (e) => e.preventDefault(), { capture: true })`)
	if s, err = p.RightClick(t.Context(), 20, 190); err != nil || !s.Own || !s.Editable || s.Link != "" {
		t.Errorf("a field on a page with its own menu: %+v, %v", s, err)
	}
	set(`(() => { const n = document.querySelector('#name'); n.value = 'some words'; n.focus(); n.setSelectionRange(5, 10); })()`)
	if text, err := p.Selected(t.Context()); err != nil || text != "words" {
		t.Errorf("selected %q, %v", text, err)
	}
	if err := p.Do("selectAll"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if text, _ := p.Selected(t.Context()); text == "some words" {
			break
		} else if time.Now().After(end) {
			t.Fatalf("select all gave %q", text)
		}
	}
	set(`document.querySelector('#name').type = 'password'`)
	set(`document.querySelector('#name').select()`)
	if text, _ := p.Selected(t.Context()); text != "" {
		t.Errorf("a password can be copied: %q", text)
	}
}
