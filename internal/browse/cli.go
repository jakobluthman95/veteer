package browse

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const cliUsage = `Usage:
  dgm browser open <address>         open a page, such as localhost:3000
  dgm browser look [ref]             the page as text, or one part of it
  dgm browser click <ref>            click a part of the page
  dgm browser hover <ref>            move the mouse to it
  dgm browser type <ref> <text> [--enter]
                                     replace what's in a field, or choose an option
  dgm browser press <key>            press a key, such as Enter or Shift+Tab
  dgm browser scroll [pixels]        scroll down, or up with a negative number
  dgm browser back | forward | reload

This is the browser in the Dogumentor app, where the user can watch. A ref is
the number in brackets that every command prints with the page. --picture FILE
also writes a JPEG of what's in view. Sites that aren't on this computer need
the user's permission, which the app asks for.
`

// Run is dgm browser.
func Run(docsDir string, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Print(cliUsage)
		return nil
	}
	in, picture, err := parse(args)
	if err != nil {
		return err
	}
	out, err := Ask(docsDir, in)
	if err != nil {
		return err
	}
	fmt.Print(out.Text())
	if picture != "" {
		return os.WriteFile(picture, out.Picture, 0o600)
	}
	return nil
}

func parse(args []string) (in Request, picture string, err error) {
	in = Request{Agent: "An agent", Do: args[0]}
	fs := flag.NewFlagSet(in.Do, flag.ContinueOnError)
	fs.StringVar(&picture, "picture", "", "write a JPEG of what's in view here")
	fs.BoolVar(&in.Enter, "enter", false, "press Enter after typing")
	var pos []string
	for rest := args[1:]; len(rest) > 0; {
		// A negative number is a distance, not a flag.
		if _, err := strconv.ParseFloat(rest[0], 64); err == nil || !strings.HasPrefix(rest[0], "-") {
			pos, rest = append(pos, rest[0]), rest[1:]
			continue
		}
		if rest[0] == "--" {
			pos = append(pos, rest[1:]...)
			break
		}
		if err := fs.Parse(rest); err != nil {
			return in, "", err
		}
		rest = fs.Args()
	}
	in.Picture = picture != ""
	want := map[string][2]int{Open: {1, 1}, Look: {0, 1}, Click: {1, 1}, Hover: {1, 1}, Type: {2, 2}, Press: {1, 1}, Scroll: {0, 1}, Back: {}, Forward: {}, Reload: {}}
	n, ok := want[in.Do]
	if !ok || len(pos) < n[0] || len(pos) > n[1] {
		return in, "", errors.New("see dgm browser --help for how to use this")
	}
	if len(pos) == 0 {
		return in, picture, nil
	}
	switch in.Do {
	case Open:
		in.Address = pos[0]
	case Press:
		in.Key = pos[0]
	case Scroll:
		if in.By, err = strconv.ParseFloat(pos[0], 64); err != nil {
			return in, "", errors.New("the distance has to be a number of pixels")
		}
	default:
		if in.Ref, err = strconv.Atoi(strings.Trim(pos[0], "[]")); err != nil {
			return in, "", errors.New("the ref has to be the number in brackets from dgm browser look")
		}
		if in.Do == Type {
			in.Text = pos[1]
		}
	}
	return in, picture, nil
}
