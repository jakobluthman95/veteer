package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// ErrNoBrowser means that no Chromium browser was found.
var ErrNoBrowser = errors.New("no Chrome, Edge, Brave or Chromium was found on this computer")

// Find looks for an installed Chromium browser. DGM_BROWSER names another one.
func Find() (string, error) {
	if p := os.Getenv("DGM_BROWSER"); p != "" {
		return p, nil
	}
	var paths []string
	switch runtime.GOOS {
	case "darwin":
		home, _ := os.UserHomeDir()
		for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
			for _, name := range []string{"Google Chrome", "Chromium", "Microsoft Edge", "Brave Browser"} {
				paths = append(paths, filepath.Join(dir, name+".app", "Contents", "MacOS", name))
			}
		}
	case "windows":
		for _, dir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
			for _, name := range []string{`Google\Chrome\Application\chrome.exe`, `Chromium\Application\chrome.exe`, `Microsoft\Edge\Application\msedge.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`} {
				paths = append(paths, filepath.Join(dir, name))
			}
		}
	default:
		for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
			if p, err := exec.LookPath(name); err == nil {
				return p, nil
			}
		}
	}
	for _, p := range paths {
		if i, err := os.Stat(p); err == nil && !i.IsDir() {
			return p, nil
		}
	}
	return "", ErrNoBrowser
}

// Browser is a running browser without a window of its own.
type Browser struct {
	c   *conn
	cmd *exec.Cmd
}

// Start runs the browser at path with a profile of its own, apart from the
// one the user browses with.
func Start(path, profile string, scale float64) (*Browser, error) {
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return nil, err
	}
	cmd := exec.Command(path, "--headless=new", "--remote-debugging-pipe", "--user-data-dir="+profile,
		"--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-extensions", "--disable-component-update",
		// There is one page, so Guard opens new windows in it.
		"--block-new-web-contents",
		// Otherwise macOS asks for the keychain password.
		"--use-mock-keychain", "--password-store=basic",
		// The pictures of a page have as many pixels as the screen would.
		fmt.Sprintf("--force-device-scale-factor=%g", scale),
		"about:blank")
	theirIn, ourOut, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	ourIn, theirOut, err := os.Pipe()
	if err != nil {
		return nil, errors.Join(err, theirIn.Close(), ourOut.Close())
	}
	cmd.ExtraFiles = []*os.File{theirIn, theirOut} // it reads from 3 and writes to 4
	err = cmd.Start()
	_, _ = theirIn.Close(), theirOut.Close()
	if err != nil {
		return nil, errors.Join(err, ourIn.Close(), ourOut.Close())
	}
	b := &Browser{c: newConn(ourIn, ourOut), cmd: cmd}
	go func() {
		_ = cmd.Wait()
		_, _ = ourIn.Close(), ourOut.Close()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := b.c.call(ctx, "", "Browser.getVersion", nil, nil); err != nil {
		b.Close()
		return nil, err
	}
	return b, nil
}

// Done is closed when the browser has quit.
func (b *Browser) Done() <-chan struct{} { return b.c.done }

// Close quits the browser.
func (b *Browser) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = b.c.call(ctx, "", "Browser.close", nil, nil)
	select {
	case <-b.c.done:
	case <-ctx.Done():
		_ = b.cmd.Process.Kill()
	}
}
