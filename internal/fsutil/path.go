// Package fsutil provides path helpers and include-glob matching for bgb.
package fsutil

import (
	"os"
	"path/filepath"
	"strings"
)

// ExpandHome turns "~/x" into "$HOME/x". Other paths pass through cleaned.
func ExpandHome(p string) (string, error) {
	if p == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home, nil
	}
	if strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, p[2:]), nil
	}
	return filepath.Clean(p), nil
}

// RelSlash returns path relative to root using forward slashes.
func RelSlash(root, full string) (string, error) {
	rel, err := filepath.Rel(root, full)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}
