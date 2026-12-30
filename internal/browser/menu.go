package browser

import (
	"context"
	"encoding/json"
	"fmt"
)

// Spot is what a right-click hit, to make a menu for.
type Spot struct {
	// Own means that the page showed a menu of its own.
	Own      bool   `json:"own"`
	Link     string `json:"link"`
	Image    string `json:"image"`
	Selected string `json:"selected"`
	Editable bool   `json:"editable"`
}

// selected is the marked text, also in a field; never a password.
const selected = `const selected = () => {
  let a = document.activeElement;
  while (a && a.shadowRoot && a.shadowRoot.activeElement) a = a.shadowRoot.activeElement;
  if (a && (a.tagName === 'TEXTAREA' || a.tagName === 'INPUT')) {
    if (a.type === 'password') return '';
    try { if (a.selectionStart !== null && a.selectionEnd > a.selectionStart) return a.value.slice(a.selectionStart, a.selectionEnd); } catch { return ''; }
  }
  return String(getSelection());
};`

// Selected gives the text that is marked on the page.
func (p *Page) Selected(ctx context.Context) (text string, err error) {
	err = p.Eval(ctx, `(() => { `+selected+` return selected(); })()`, &text)
	return text, err
}

// RightClick clicks with the right button and tells what is there.
func (p *Page) RightClick(ctx context.Context, x, y float64) (*Spot, error) {
	const kept = `Symbol.for('dogumentor.menu')`
	if err := p.Eval(ctx, `void (() => { window[`+kept+`] = false; addEventListener('contextmenu', (e) => { window[`+kept+`] = e.defaultPrevented; }, { once: true }); })()`, nil); err != nil {
		return nil, err
	}
	for _, kind := range []string{"mousePressed", "mouseReleased"} {
		buttons := 0
		if kind == "mousePressed" {
			buttons = 2
		}
		event := map[string]any{"type": kind, "x": x, "y": y, "button": "right", "buttons": buttons, "clickCount": 1}
		if err := p.call(ctx, "Input.dispatchMouseEvent", event, nil); err != nil {
			return nil, err
		}
	}
	s := &Spot{}
	err := p.Eval(ctx, fmt.Sprintf(`(() => { %s
  const own = !!window[%s]; delete window[%s];
  let el = document.elementFromPoint(%g, %g);
  while (el && el.shadowRoot) { const inner = el.shadowRoot.elementFromPoint(%g, %g); if (!inner || inner === el) break; el = inner; }
  const link = el && el.closest('a[href]'), image = el && el.closest('img');
  const field = el && el.closest('input, textarea');
  return { own, link: link && /^https?:/.test(link.href) ? link.href : '', image: image && /^https?:/.test(image.currentSrc) ? image.currentSrc : '', selected: selected(),
    editable: !!(field ? !field.readOnly && !field.disabled : el && el.isContentEditable) };
})()`, selected, kept, kept, x, y, x, y), s)
	return s, err
}

// Do runs an editing command, such as "selectAll", in the page.
func (p *Page) Do(command string) error {
	b, err := json.Marshal(map[string]any{"type": "rawKeyDown", "commands": []string{command}})
	if err != nil {
		return err
	}
	return p.Input("Input.dispatchKeyEvent", b)
}
