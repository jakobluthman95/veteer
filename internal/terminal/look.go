package terminal

// Look is how a terminal looks and behaves, copied from a profile in the
// user's own terminal app.
type Look struct {
	// ID is the app and its profile, such as "iterm:<guid>".
	ID        string `json:"id"`
	App       string `json:"app"`
	Profile   string `json:"profile"`
	IsDefault bool   `json:"isDefault"`

	Light Colors `json:"light"`
	Dark  Colors `json:"dark"`

	Font          string  `json:"font"`
	FontWeight    int     `json:"fontWeight"`
	FontSize      float64 `json:"fontSize"`
	LineHeight    float64 `json:"lineHeight"`
	LetterSpacing float64 `json:"letterSpacing"`

	// Cursor is block, bar or underline.
	Cursor       string `json:"cursor"`
	Blink        bool   `json:"blink"`
	Scrollback   int    `json:"scrollback"`
	OptionIsMeta bool   `json:"optionIsMeta"`
	BrightBold   bool   `json:"brightBold"`

	// Skipped names what the profile uses that Dogumentor can't copy.
	Skipped []string `json:"skipped"`
}

// Colors are CSS colors. ANSI holds the 16 colors programs pick from.
type Colors struct {
	Background    string   `json:"background"`
	Foreground    string   `json:"foreground"`
	Cursor        string   `json:"cursor"`
	CursorText    string   `json:"cursorText"`
	Selection     string   `json:"selection"`
	SelectionText string   `json:"selectionText"`
	ANSI          []string `json:"ansi"`
}

// Preferred is the look to start with: the default profile of the first app.
func Preferred(looks []Look) *Look {
	for i := range looks {
		if looks[i].IsDefault {
			return &looks[i]
		}
	}
	return nil
}
