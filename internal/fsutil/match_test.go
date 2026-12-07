package fsutil

import "testing"

func TestMatchInclude(t *testing.T) {
	inc := []string{"config.toml", "hooks/**", "skills/**"}
	cases := []struct {
		rel  string
		want bool
	}{
		{"config.toml", true},
		{"other.toml", false},
		{"hooks/a.json", true},
		{"hooks/x/y", true},
		{"skills/foo/SKILL.md", true},
		{"sessions/x", false},
	}
	for _, c := range cases {
		if got := MatchInclude(c.rel, inc); got != c.want {
			t.Fatalf("%s: got %v want %v", c.rel, got, c.want)
		}
	}
}
