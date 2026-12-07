package fsutil

import (
	"path/filepath"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// MatchInclude reports whether a slash-separated path relative to a profile root
// matches any include pattern (doublestar; "***" accepted as "**").
func MatchInclude(rel string, patterns []string) bool {
	rel = filepath.ToSlash(rel)
	rel = strings.TrimPrefix(rel, "./")
	for _, pat := range patterns {
		pat = strings.TrimPrefix(pat, "/")
		pat = strings.ReplaceAll(pat, "***", "**")
		if ok, err := doublestar.Match(pat, rel); err == nil && ok {
			return true
		}
	}
	return false
}
