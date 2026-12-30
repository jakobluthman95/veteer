package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"strings"
	"time"
)

// Point is a place in the page's view, in CSS pixels.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Find scrolls to an element, and gives the place to click it. It refuses one
// that something else covers.
func (p *Page) Find(ctx context.Context, ref int) (Point, error) {
	var at struct {
		Point
		Gone    bool   `json:"gone"`
		Hidden  bool   `json:"hidden"`
		Covered string `json:"covered"`
	}
	err := p.on(ctx, ref, `async function () {
  const el = this.nodeType === 1 ? this : this.parentElement;
  if (!el || !el.isConnected) return { gone: true };
  el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
  await new Promise((r) => setTimeout(r, 50));
  const seen = [...el.getClientRects()].filter((r) => r.width > 0 && r.height > 0);
  if (!seen.length || getComputedStyle(el).visibility === 'hidden') return { hidden: true };
  let covered = '';
  for (const r of seen) {
    const x = (Math.max(r.left, 0) + Math.min(r.right, innerWidth)) / 2, y = (Math.max(r.top, 0) + Math.min(r.bottom, innerHeight)) / 2;
    let hit = document.elementFromPoint(x, y);
    while (hit && hit.shadowRoot) { const inner = hit.shadowRoot.elementFromPoint(x, y); if (!inner || inner === hit) break; hit = inner; }
    let own = false;
    for (let e = hit; e && !own; e = e.parentElement || (e.getRootNode().host)) own = e === el || e.control === el;
    if (own || (hit && hit.contains(el))) return { x, y };
    if (hit) covered = '<' + hit.tagName.toLowerCase() + (hit.id ? ' id=' + hit.id : '') + (typeof hit.className === 'string' && hit.className ? ' class=' + hit.className.slice(0, 80) : '') + '>';
  }
  return covered ? { covered } : { hidden: true };
}`, &at)
	switch {
	case err != nil:
		return Point{}, err
	case at.Gone:
		return Point{}, errGone
	case at.Hidden:
		return Point{}, errors.New("that part can't be seen on the page, so it can't be clicked")
	case at.Covered != "":
		return Point{}, fmt.Errorf("%q is in front of that part, so a click wouldn't reach it", at.Covered)
	}
	return at.Point, nil
}

func (p *Page) mouse(ctx context.Context, kind string, at Point, more map[string]any) error {
	event := map[string]any{"type": kind, "x": at.X, "y": at.Y}
	for k, v := range more {
		event[k] = v
	}
	return p.call(ctx, "Input.dispatchMouseEvent", event, nil)
}

// Hover moves the mouse to a place.
func (p *Page) Hover(ctx context.Context, at Point) error {
	return p.mouse(ctx, "mouseMoved", at, nil)
}

// Click clicks a place.
func (p *Page) Click(ctx context.Context, at Point) error {
	if err := p.Hover(ctx, at); err != nil {
		return err
	}
	if err := p.mouse(ctx, "mousePressed", at, map[string]any{"button": "left", "buttons": 1, "clickCount": 1}); err != nil {
		return err
	}
	return p.mouse(ctx, "mouseReleased", at, map[string]any{"button": "left", "clickCount": 1})
}

// Scroll turns the mouse wheel at a place. A positive number goes down.
func (p *Page) Scroll(ctx context.Context, at Point, by float64) error {
	return p.mouse(ctx, "mouseWheel", at, map[string]any{"deltaX": 0, "deltaY": by})
}

// Fill replaces what's in a field, or chooses an option of a list by its text.
func (p *Page) Fill(ctx context.Context, ref int, text string) error {
	var res struct {
		Problem string `json:"problem"`
		Done    bool   `json:"done"`
	}
	err := p.on(ctx, ref, `function (text) {
  let el = this.nodeType === 1 ? this : this.parentElement;
  if (!el || !el.isConnected) return { problem: 'gone' };
  el = el.closest('input, textarea, select, [contenteditable]') || el.control || el;
  const tell = () => { for (const t of ['input', 'change']) el.dispatchEvent(new Event(t, { bubbles: true })); return { done: true }; };
  if (el.disabled || el.readOnly) return { problem: 'that field can\'t be changed: it is ' + (el.disabled ? 'disabled' : 'read-only') };
  if (el.tagName === 'SELECT') {
    const o = [...el.options].find((o) => o.label.trim() === text.trim()) || [...el.options].find((o) => o.value === text);
    if (!o) return { problem: 'there is no such option; the options are: ' + [...el.options].slice(0, 50).map((o) => o.label.trim()).join(', ') };
    if (el.multiple) o.selected = true; else el.value = o.value;
    return tell();
  }
  if (el.tagName === 'INPUT') {
    if (el.type === 'file') return { problem: 'files can\'t be chosen in this browser yet' };
    if (['checkbox', 'radio', 'button', 'submit', 'reset', 'image'].includes(el.type)) return { problem: 'that isn\'t a text field; click it instead' };
    if (['date', 'time', 'datetime-local', 'month', 'week', 'color', 'range'].includes(el.type)) {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, text);
      if (!el.value && text) return { problem: 'the field didn\'t take that; a ' + el.type + ' field needs the HTML format, such as 2030-01-31 or 14:30' };
      return tell();
    }
  } else if (el.tagName !== 'TEXTAREA' && !el.isContentEditable) return { problem: 'that isn\'t a field' };
  el.scrollIntoView({ block: 'center', behavior: 'instant' });
  el.focus();
  return {};
}`, &res, text)
	switch {
	case err != nil:
		return err
	case res.Problem == "gone":
		return errGone
	case res.Problem != "":
		return errors.New(res.Problem)
	case res.Done:
		return nil
	}
	if err := p.Do("selectAll"); err != nil {
		return err
	}
	if text == "" {
		return p.Do("deleteBackward")
	}
	return p.call(ctx, "Input.insertText", map[string]any{"text": text}, nil)
}

type key struct {
	name, code, text string
	number           int
}

var keys = map[string]key{
	"enter": {"Enter", "Enter", "\r", 13}, "tab": {"Tab", "Tab", "", 9}, "escape": {"Escape", "Escape", "", 27}, "space": {" ", "Space", " ", 32},
	"backspace": {"Backspace", "Backspace", "", 8}, "delete": {"Delete", "Delete", "", 46},
	"arrowleft": {"ArrowLeft", "ArrowLeft", "", 37}, "arrowup": {"ArrowUp", "ArrowUp", "", 38}, "arrowright": {"ArrowRight", "ArrowRight", "", 39}, "arrowdown": {"ArrowDown", "ArrowDown", "", 40},
	"pageup": {"PageUp", "PageUp", "", 33}, "pagedown": {"PageDown", "PageDown", "", 34}, "end": {"End", "End", "", 35}, "home": {"Home", "Home", "", 36},
}

var modifiers = map[string]int{"alt": 1, "control": 2, "ctrl": 2, "meta": 4, "cmd": 4, "shift": 8}

// Press presses a key, such as Enter, a, or Shift+Tab.
func (p *Page) Press(ctx context.Context, name string) error {
	held, last := 0, name
	for {
		before, after, ok := strings.Cut(last, "+")
		m := modifiers[strings.ToLower(before)]
		if !ok || m == 0 || after == "" {
			break
		}
		held, last = held|m, after
	}
	k, ok := keys[strings.ToLower(last)]
	if r := []rune(last); !ok && len(r) == 1 {
		k, ok = key{name: last, text: last}, true
		if up := strings.ToUpper(last); up >= "A" && up <= "Z" {
			k.code, k.number = "Key"+up, int(up[0])
		} else if last >= "0" && last <= "9" {
			k.code, k.number = "Digit"+last, int(last[0])
		}
	}
	if !ok {
		return errors.New("unknown key; use one character, or Enter, Tab, Escape, Space, Backspace, Delete, ArrowUp, ArrowDown, ArrowLeft, ArrowRight, Home, End, PageUp or PageDown, with Shift+, Control+, Alt+ or Meta+ before it if needed")
	}
	event := map[string]any{"type": "rawKeyDown", "key": k.name, "code": k.code, "windowsVirtualKeyCode": k.number, "modifiers": held}
	if k.text != "" && held&^8 == 0 {
		event["type"], event["text"] = "keyDown", k.text
	}
	if err := p.call(ctx, "Input.dispatchKeyEvent", event, nil); err != nil {
		return err
	}
	event["type"] = "keyUp"
	delete(event, "text")
	return p.call(ctx, "Input.dispatchKeyEvent", event, nil)
}

// Settle waits until the page has loaded and stopped changing, 8 seconds at
// most. It tells whether the page has loaded.
func (p *Page) Settle(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	for wait := 100 * time.Millisecond; ; wait = 50 * time.Millisecond {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return false
		}
		var ready bool
		err := p.Eval(ctx, `new Promise((tell) => {
  if (document.readyState !== 'complete') return setTimeout(tell, 100, false);
  let quiet;
  const done = () => { seen.disconnect(); clearTimeout(quiet); clearTimeout(most); tell(true); };
  const seen = new MutationObserver(() => { clearTimeout(quiet); quiet = setTimeout(done, 200); });
  const most = setTimeout(done, 2000);
  quiet = setTimeout(done, 200);
  seen.observe(document, { subtree: true, childList: true, characterData: true });
})`, &ready)
		if err == nil && ready {
			return true
		}
	}
}

// View takes a JPEG of what's in view, with a pixel for each CSS pixel.
func (p *Page) View(ctx context.Context) ([]byte, error) {
	var width int
	if err := p.Eval(ctx, `innerWidth`, &width); err != nil {
		return nil, err
	}
	// Chrome would make the picture smaller by resizing the page, which the
	// user would see.
	b, err := p.capture(ctx, map[string]any{"format": "jpeg", "quality": 95, "captureBeyondViewport": false})
	if err != nil {
		return nil, err
	}
	return shrink(b, width)
}

// capture takes a picture. Chrome sets the page's size for that and puts it
// back afterwards, so Size has to wait.
func (p *Page) capture(ctx context.Context, how map[string]any) ([]byte, error) {
	p.sizing.Lock()
	defer p.sizing.Unlock()
	var res struct {
		Data []byte `json:"data"`
	}
	err := p.call(ctx, "Page.captureScreenshot", how, &res)
	return res.Data, err
}

// shrink makes a JPEG as narrow as width, if it's wider.
func shrink(b []byte, width int) ([]byte, error) {
	from, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	w, h := from.Bounds().Dx(), from.Bounds().Dy()
	if width <= 0 || w <= width {
		return b, nil
	}
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(src, src.Bounds(), from, from.Bounds().Min, draw.Src)
	height := max(1, (h*width+w/2)/w)
	to := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		y0, y1 := y*h/height, (y+1)*h/height
		for x := range width {
			x0, x1 := x*w/width, (x+1)*w/width
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				for i := src.PixOffset(x0, sy); i < src.PixOffset(x1, sy); i += 4 {
					for c := range sum {
						sum[c] += int(src.Pix[i+c])
					}
				}
			}
			n, at := (y1-y0)*(x1-x0), to.PixOffset(x, y)
			for c := range sum {
				to.Pix[at+c] = uint8(sum[c] / n)
			}
		}
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, to, &jpeg.Options{Quality: 85})
	return out.Bytes(), err
}

// Guard asks allow before the page goes to another address, also when a server
// sends it on. Links that would open a window open in the page instead.
func (p *Page) Guard(ctx context.Context, allow func(url string) bool) error {
	p.b.c.handle(p.session, "Fetch.requestPaused", func(raw json.RawMessage) {
		var r struct {
			ID      string `json:"requestId"`
			Frame   string `json:"frameId"`
			Request struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		if json.Unmarshal(raw, &r) != nil {
			return
		}
		if r.Frame == p.target && !allow(r.Request.URL) {
			_, _ = p.b.c.send(p.session, "Fetch.failRequest", map[string]any{"requestId": r.ID, "errorReason": "Aborted"}, nil)
			return
		}
		_, _ = p.b.c.send(p.session, "Fetch.continueRequest", map[string]any{"requestId": r.ID}, nil)
	})
	p.b.c.handle(p.session, "Page.windowOpen", func(raw json.RawMessage) {
		var w struct {
			URL string `json:"url"`
		}
		if json.Unmarshal(raw, &w) == nil && (strings.HasPrefix(w.URL, "http://") || strings.HasPrefix(w.URL, "https://")) {
			_, _ = p.b.c.send(p.session, "Page.navigate", map[string]any{"url": w.URL}, nil)
		}
	})
	return p.call(ctx, "Fetch.enable", map[string]any{"patterns": []map[string]any{{"urlPattern": "*", "resourceType": "Document"}}}, nil)
}
