package a11y

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/preview"
)

var nativeRules = []Rule{
	{"native-press-role", "React Native: things you can press need a role", "serious"},
	{"native-press-name", "React Native: things you can press need a label", "critical"},
	{"native-input-label", "React Native: text inputs need a label", "critical"},
	{"native-state", "React Native: checkboxes, radio buttons and switches must say if they're on", "serious"},
	{"native-role-unknown", "React Native: roles must exist", "critical"},
	{"native-image-label", "React Native: images need a label, unless they're decoration", "moderate"},
}

var (
	nativeImport = regexp.MustCompile(`import\s+(?:[\w$]+\s*,\s*)?\{([^}]*)\}\s*from\s*["']react-native["']`)
	passesInside = regexp.MustCompile(`\{\s*[\w.$?]*(?i:children|render|label|title|text|name)\w*`)
)

var nativeRoles = map[string]bool{
	"adjustable": true, "alert": true, "button": true, "checkbox": true, "combobox": true, "header": true, "image": true, "imagebutton": true,
	"keyboardkey": true, "link": true, "menu": true, "menubar": true, "menuitem": true, "none": true, "progressbar": true, "radio": true,
	"radiogroup": true, "scrollbar": true, "search": true, "spinbutton": true, "summary": true, "switch": true, "tab": true, "tabbar": true,
	"tablist": true, "text": true, "timer": true, "togglebutton": true, "toolbar": true, "grid": true, "list": true, "dropdownlist": true,
	"drawerlayout": true, "slidingdrawer": true, "iconmenu": true, "viewgroup": true, "webview": true, "horizontalscrollview": true,
	"scrollview": true, "pager": true, "img": true, "heading": true,
}

// nativeNames maps the names a file uses to React Native's own components.
func nativeNames(src string) map[string]string {
	out := map[string]string{}
	for _, m := range nativeImport.FindAllStringSubmatch(src, -1) {
		for _, part := range strings.Split(m[1], ",") {
			f := strings.Fields(part)
			switch {
			case len(f) == 1:
				out[f[0]] = f[0]
			case len(f) == 3 && f[1] == "as":
				out[f[2]] = f[0]
			}
		}
	}
	return out
}

func isFalse(t preview.Tag, name string) bool {
	a, ok := t.Attr(name)
	return ok && strings.TrimSpace(strings.Trim(strings.TrimSpace(a.Value), "{}")) == "false"
}

func checkNative(src string, tags []preview.Tag) []Finding {
	names := nativeNames(src)
	if len(names) == 0 {
		return nil
	}
	var out []Finding
	for _, t := range tags {
		kind := names[t.Name]
		if kind == "" {
			continue
		}
		el := "<" + t.Name + ">"
		add := func(rule, impact, msg string) {
			out = append(out, Finding{Rule: rule, Line: t.Line, EndLine: max(t.Line, t.EndLine), Element: el, Message: msg, Impact: impact, sig: signature(t)})
		}
		role, hasRole := firstAttr(t, "accessibilityRole", "role")
		if hasRole && !role.Bound && !nativeRoles[role.Value] && !ariaRoles[role.Value] {
			add("native-role-unknown", "critical", fmt.Sprintf("accessibilityRole=%q isn't a role React Native knows, so screen readers get none.", role.Value))
		}
		if t.Spread || isFalse(t, "accessible") || hasAttr(t, "aria-hidden") || hasAttr(t, "accessibilityElementsHidden") {
			continue
		}
		_, labelled := firstAttr(t, "accessibilityLabel", "aria-label", "accessibilityLabelledBy", "aria-labelledby")
		_, press := firstAttr(t, "on:press", "on:longpress", "on:pressin")
		pressable := kind == "Pressable" || strings.HasPrefix(kind, "Touchable")
		if pressable && press {
			if !hasRole {
				add("native-press-role", "serious", el+" can be pressed but has no accessibilityRole, so screen readers don't say it's a button or link.")
			}
			if !labelled && t.Closed && !namedInside(t.Inner, names) {
				add("native-press-name", "critical", el+" has no text or accessibilityLabel, so screen readers announce it without a name.")
			}
		}
		if hasRole && !role.Bound {
			switch role.Value {
			case "checkbox", "radio", "switch":
				if _, state := firstAttr(t, "accessibilityState", "aria-checked", "aria-selected"); !state {
					add("native-state", "serious", fmt.Sprintf("%s is a %s but doesn't say if it's on. Add accessibilityState={{ checked }}.", el, role.Value))
				}
			}
		}
		switch kind {
		case "TextInput":
			if !labelled {
				add("native-input-label", "critical", el+" has no accessibilityLabel. A placeholder isn't a label: it disappears while typing.")
			}
		case "Image":
			if _, alt := t.Attr("alt"); !alt && !labelled {
				add("native-image-label", "moderate", "<"+t.Name+"> has no accessibilityLabel, so screen readers skip it. Add one, or accessible={false} if it's decoration.")
			}
		}
	}
	return out
}

// namedInside reports whether what's inside a pressable may name it.
func namedInside(inner string, names map[string]string) bool {
	if passesInside.MatchString(inner) {
		return true
	}
	for _, t := range preview.Tags(inner, false) {
		if _, ok := firstAttr(t, "accessibilityLabel", "aria-label", "alt"); ok {
			return true
		}
		if names[t.Name] == "Text" {
			return true
		}
		if names[t.Name] == "" && preview.IsComponent(t.Name) && !strings.HasSuffix(t.Name, "Icon") && !strings.HasSuffix(t.Name, "Svg") && t.Name != "Icon" && !strings.HasPrefix(t.Name, "Animated.") {
			return true
		}
	}
	return false
}
