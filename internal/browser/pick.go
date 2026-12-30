package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
)

// Rect is a part of the page's view, in CSS pixels.
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Element describes something on the page to someone who has to find it in
// the code.
type Element struct {
	Rect
	Tag      string `json:"tag"`
	Selector string `json:"selector"`
	Text     string `json:"text"`
	Name     string `json:"name"`
	// Component and File are known for pages that run a development build of
	// Vue, and Component alone for React.
	Component string `json:"component"`
	File      string `json:"file"`
	HTML      string `json:"html"`
	// Around says that the element surrounds the selected area, instead of
	// being inside it.
	Around bool `json:"around"`
}

const describe = `const describe = (el) => {
  const r = el.getBoundingClientRect(), short = (s, n) => (s = (s || '').replace(/\s+/g, ' ').trim()).length > n ? s.slice(0, n) + '…' : s;
  const selector = () => {
    const parts = [];
    for (let e = el; e && e.nodeType === 1 && e !== document.documentElement; e = e.parentElement) {
      if (e.id && document.querySelectorAll('#' + CSS.escape(e.id)).length === 1) { parts.unshift('#' + CSS.escape(e.id)); break; }
      const same = e.parentElement ? [...e.parentElement.children].filter((x) => x.tagName === e.tagName) : [];
      parts.unshift(e.tagName.toLowerCase() + (same.length > 1 ? ':nth-of-type(' + (same.indexOf(e) + 1) + ')' : ''));
    }
    return parts.join(' > ');
  };
  let component = '', file = '';
  for (let e = el; e && !component; e = e.parentElement) {
    for (let v = e.__vueParentComponent; v && !component; v = v.parent) {
      file = v.type.__file || '';
      component = v.type.name || v.type.__name || file.split('/').pop().replace(/\.vue$/, '');
    }
    const key = Object.keys(e).find((k) => k.startsWith('__reactFiber$'));
    for (let f = key && e[key]; f && !component; f = f.return) {
      const t = typeof f.type === 'object' && f.type ? f.type.render || f.type.type : f.type;
      if (typeof t === 'function') component = t.displayName || t.name || '';
    }
  }
  return { x: r.x, y: r.y, width: r.width, height: r.height, tag: el.tagName.toLowerCase(), selector: selector(), text: short(el.innerText, 200),
    name: short(el.getAttribute('aria-label') || el.getAttribute('alt') || el.getAttribute('title') || el.getAttribute('placeholder'), 100),
    component, file, html: short(el.cloneNode(false).outerHTML, 500) };
};`

// At describes the element at a point, or gives nil.
func (p *Page) At(ctx context.Context, x, y float64) (*Element, error) {
	var el *Element
	err := p.Eval(ctx, fmt.Sprintf(`(() => { %s
  let el = document.elementFromPoint(%g, %g);
  while (el && el.shadowRoot) { const inner = el.shadowRoot.elementFromPoint(%g, %g); if (!inner || inner === el) break; el = inner; }
  return el ? describe(el) : null;
})()`, describe, x, y, x, y), &el)
	return el, err
}

// In describes the elements that are completely inside a part of the view:
// the outermost ones, 20 at most. If there are none, it describes the smallest
// element around that part.
func (p *Page) In(ctx context.Context, r Rect) ([]Element, error) {
	b, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	out := []Element{}
	err = p.Eval(ctx, fmt.Sprintf(`(() => { %s
  const a = %s, found = [];
  const look = (el) => {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0 && r.left >= a.x && r.top >= a.y && r.right <= a.x + a.width && r.bottom <= a.y + a.height) { if (getComputedStyle(el).visibility !== 'hidden') found.push(el); return; }
    for (const c of el.children) if (found.length < 20) look(c);
  };
  look(document.body);
  if (found.length) return found.slice(0, 20).map(describe);
  let el = document.elementFromPoint(a.x + a.width / 2, a.y + a.height / 2);
  const around = (r) => r.left <= a.x && r.top <= a.y && r.right >= a.x + a.width && r.bottom >= a.y + a.height;
  while (el && el !== document.body && !around(el.getBoundingClientRect())) el = el.parentElement;
  return [{ ...describe(el || document.body), around: true }];
})()`, describe, b), &out)
	return out, err
}

// Shot takes a PNG of a part of the view.
func (p *Page) Shot(ctx context.Context, r Rect) ([]byte, error) {
	var width float64
	if err := p.Eval(ctx, `innerWidth`, &width); err != nil {
		return nil, err
	}
	b, err := p.capture(ctx, map[string]any{"format": "png", "optimizeForSpeed": true, "captureBeyondViewport": false})
	if err != nil {
		return nil, err
	}
	all, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	scale := float64(all.Bounds().Dx()) / max(width, 1)
	px := func(v float64) int { return int(math.Round(v * scale)) }
	part := image.Rect(px(r.X), px(r.Y), px(r.X+r.Width), px(r.Y+r.Height)).Intersect(all.Bounds())
	if part.Empty() {
		return nil, errors.New("that part isn't in view")
	}
	to := image.NewRGBA(image.Rect(0, 0, part.Dx(), part.Dy()))
	draw.Draw(to, to.Bounds(), all, part.Min, draw.Src)
	var out bytes.Buffer
	err = png.Encode(&out, to)
	return out.Bytes(), err
}
