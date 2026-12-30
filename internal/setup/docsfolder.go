package setup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// SetDocsDirSetting records the docs folder in the settings file
// (VTR_DIR), changing only that line. An empty dir removes the setting, so
// the default (~/dev/md) applies.
func SetDocsDirSetting(dir string) error {
	path := ConfigEnvFile()
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if old == nil {
		old = []byte(envTemplate)
	}
	line := ""
	if dir != "" {
		line = "VTR_DIR=" + quoteEnv(dir)
	}
	lines := strings.Split(string(old), "\n")
	done := false
	for i, l := range lines {
		t := dogumentorEnvKey.ReplaceAllString(strings.TrimSpace(l), "${1}VTR_")
		if strings.HasPrefix(t, "VTR_DIR=") || (!done && strings.HasPrefix(t, "# VTR_DIR=")) {
			if done || line == "" {
				if strings.HasPrefix(t, "VTR_DIR=") {
					lines[i] = "# " + t
				}
				continue
			}
			lines[i] = line
			done = true
		}
	}
	if !done && line != "" {
		lines = append(lines, line, "")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
