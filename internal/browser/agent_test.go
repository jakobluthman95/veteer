package browser

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

const agentPage = `<!doctype html><title>Shop</title><style>body{margin:0}#over{position:fixed;left:0;top:0;width:200px;height:40px;background:#ccc}</style>
<div style="height:60px"></div><h1>Cart</h1>
<label>Email <input id=email type=email value="old@example.com"></label><label>Secret <input id=pw type=password value="hunter2"></label>
<label>Size <select id=size><option value=s>Small</option><option value=l>Large</option></select></label>
<label>Day <input id=day type=date></label><label><input id=ok type=checkbox> Accept</label>
<div id=plain onclick="document.title='plain'">Plain thing</div>
<div style="height:3000px"></div><button id=buy onclick="this.textContent='Bought '+document.querySelector('#email').value">Buy</button>
<a href="/two" target=_blank>Second page</a><a href="/away">Away</a>
<button id=under style="position:absolute;left:10px;top:3000px;width:100px;height:20px">Under</button><div style="position:absolute;left:0;top:2990px;width:200px;height:40px;background:#ccc" class=cover></div>
<form onsubmit="document.title='sent';return false"><input aria-label=Search></form>
<script>console.error('Broken', 42); fetch('/missing')</script>`

func ref(t *testing.T, outline, line string) int {
	t.Helper()
	m := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(line) + `.*\[(\d+)\]$`).FindStringSubmatch(outline)
	if m == nil {
		t.Fatalf("no line %q in:\n%s", line, outline)
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func TestAgentUsesPage(t *testing.T) {
	path, err := Find()
	if err != nil {
		t.Skip(err)
	}
	var away atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { away.Add(1); fmt.Fprint(w, "away") }))
	defer other.Close()
	mux := http.NewServeMux()
	page := func(html string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, html)
		}
	}
	mux.HandleFunc("/{$}", page(agentPage))
	mux.HandleFunc("/two", page(`<title>Two</title><h1>Second</h1>`))
	mux.Handle("/away", http.RedirectHandler(other.URL, http.StatusFound))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	b, err := Start(path, t.TempDir(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	ctx := t.Context()
	p, err := b.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(p.Size(ctx, 1000, 700, 0))
	var asked atomic.Int32
	must(p.Guard(ctx, func(url string) bool {
		if strings.HasPrefix(url, other.URL) {
			asked.Add(1)
			return false
		}
		return true
	}))
	must(p.Go(ctx, srv.URL))
	if !p.Settle(ctx) {
		t.Fatal("the page didn't load")
	}
	look := func() string {
		t.Helper()
		p.Settle(ctx)
		o, _, err := p.Outline(ctx, 0)
		must(err)
		return o
	}
	o := look()
	t.Log("\n" + o)
	if strings.Contains(o, "hunter2") {
		t.Error("the outline has the password")
	}
	if got := strings.Join(p.Problems(), "\n"); !strings.Contains(got, "Broken 42") || !strings.Contains(got, "404") {
		t.Errorf("problems = %q", got)
	}
	must(p.Fill(ctx, ref(t, o, `textbox "Email"`), "new@example.com"))
	must(p.Fill(ctx, ref(t, o, `combobox "Size"`), "Large"))
	must(p.Fill(ctx, ref(t, o, `Date "Day"`), "2030-01-31"))
	click := func(line string) {
		t.Helper()
		at, err := p.Find(ctx, ref(t, look(), line))
		must(err)
		must(p.Click(ctx, at))
	}
	click(`checkbox "Accept"`)
	click(`button "Buy"`)
	var state string
	p.Settle(ctx)
	must(p.Eval(ctx, `[email.value, size.value, day.value, ok.checked, buy.textContent].join('|')`, &state))
	if state != "new@example.com|l|2030-01-31|true|Bought new@example.com" {
		t.Errorf("state = %s", state)
	}
	if err := p.Fill(ctx, ref(t, o, `combobox "Size"`), "Huge"); err == nil || !strings.Contains(err.Error(), "Small, Large") {
		t.Errorf("unknown option: %v", err)
	}
	if _, err := p.Find(ctx, ref(t, o, `button "Under"`)); err == nil || !strings.Contains(err.Error(), "cover") {
		t.Errorf("covered button: %v", err)
	}
	if _, err := p.Find(ctx, 999999); err == nil {
		t.Error("found an element that isn't there")
	}
	click(`text "Plain thing"`)
	if _, title, _ := p.Where(ctx); title != "plain" {
		t.Errorf("clicking an element without a role: title %q", title)
	}
	must(p.Fill(ctx, ref(t, o, `textbox "Search"`), "cup"))
	must(p.Press(ctx, "Enter"))
	p.Settle(ctx)
	if _, title, _ := p.Where(ctx); title != "sent" {
		t.Errorf("Enter didn't send the form: title %q", title)
	}
	if b, err := p.View(ctx); err != nil {
		t.Error(err)
	} else if c, err := jpeg.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width != 1000 || c.Height != 700 {
		t.Errorf("picture %dx%d, %v", c.Width, c.Height, err)
	}
	click(`link "Away"`)
	p.Settle(ctx)
	if at, _, _ := p.Where(ctx); at != srv.URL+"/" || asked.Load() == 0 || away.Load() != 0 {
		t.Errorf("a redirect got past the guard: at %s, asked %d, requests %d", at, asked.Load(), away.Load())
	}
	click(`link "Second page"`)
	if o := look(); !strings.Contains(o, `heading "Second"`) {
		t.Errorf("a link to a new window didn't open: %s", o)
	}
	if got := p.Problems(); len(got) != 0 {
		t.Errorf("problems of the page before: %q", got)
	}
}
