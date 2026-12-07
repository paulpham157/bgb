package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paulpham157/grokbuildpack/internal/pack"
	"github.com/paulpham157/grokbuildpack/internal/profile"
)

func TestBackupPreserveSymlinksFlag(t *testing.T) {
	home := t.TempDir()
	dest := t.TempDir()
	hooks := filepath.Join(home, ".grok", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hooks, "real.json"), []byte("{\"a\":1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.json", filepath.Join(hooks, "link.json")); err != nil {
		t.Fatal(err)
	}

	if err := cmdBackup([]string{
		"--profile", "grok-build",
		"--home", home,
		"--dest", dest,
		"--preserve-symlinks",
	}); err != nil {
		t.Fatal(err)
	}

	archive := oneArchive(t, dest)
	reg, err := profile.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := reg.Resolve(profile.ResolveOptions{
		Profiles: []profile.ProfileID{"grok-build"},
	})
	if err != nil {
		t.Fatal(err)
	}
	home2 := t.TempDir()
	if _, err := pack.Restore(archive, profiles, pack.RestoreOptions{Home: home2}); err != nil {
		t.Fatal(err)
	}
	got, err := os.Readlink(filepath.Join(home2, ".grok", "hooks", "link.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got != "real.json" {
		t.Fatalf("symlink target: got %q want %q", got, "real.json")
	}
}

func oneArchive(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var hit string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tar.gz") {
			continue
		}
		if hit != "" {
			t.Fatalf("two archives in %s", dir)
		}
		hit = filepath.Join(dir, e.Name())
	}
	if hit == "" {
		t.Fatal("no archive")
	}
	return hit
}
