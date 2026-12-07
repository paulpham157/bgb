package pack

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paulpham157/grokbuildpack/internal/profile"
)

func TestBackupRestoreRoundTrip(t *testing.T) {
	home := t.TempDir()
	dest := t.TempDir()

	grok := filepath.Join(home, ".grok")
	_ = os.MkdirAll(filepath.Join(grok, "hooks"), 0o755)
	_ = os.MkdirAll(filepath.Join(grok, "sessions"), 0o755)
	_ = os.WriteFile(filepath.Join(grok, "config.toml"), []byte("x=1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(grok, "hooks", "a.json"), []byte("{}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(grok, "sessions", "skip"), []byte("no\n"), 0o644)
	_ = os.WriteFile(filepath.Join(grok, "auth.json"), []byte("secret\n"), 0o644)

	reg, err := profile.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := reg.Resolve(profile.ResolveOptions{
		Profiles: []profile.ProfileID{"grok-build"},
		Home:     home,
	})
	if err != nil {
		t.Fatal(err)
	}

	archive, err := Backup(profiles, BackupOptions{DestDir: dest, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatal(err)
	}

	// Restore into a fresh home. Nothing to rename.
	home2 := t.TempDir()
	baks, err := Restore(archive, profiles, RestoreOptions{Home: home2})
	if err != nil {
		t.Fatal(err)
	}
	if len(baks) != 0 {
		t.Fatalf("fresh home bak paths: %v", baks)
	}
	assertNoBakSiblings(t, home2)
	got, err := os.ReadFile(filepath.Join(home2, ".grok", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "x=1\n" {
		t.Fatalf("config: %q", got)
	}
	if _, err := os.Stat(filepath.Join(home2, ".grok", "hooks", "a.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home2, ".grok", "sessions", "skip")); err == nil {
		t.Fatal("sessions should not restore")
	}
	if _, err := os.Stat(filepath.Join(home2, ".grok", "auth.json")); err == nil {
		t.Fatal("auth should not restore")
	}
}

func TestRestoreMovesExistingRootsAside(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, ".grok", "config.toml"), "new-grok\n")
	writeFile(t, filepath.Join(src, ".cursor", "mcp.json"), "new-cursor\n")

	profiles := mustProfiles(t, "grok-build", "cursor")
	archive := mustBackup(t, profiles, src)

	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".grok", "config.toml"), "old-grok\n")
	writeFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker-grok\n")
	writeFile(t, filepath.Join(home, ".cursor", "mcp.json"), "old-cursor\n")
	writeFile(t, filepath.Join(home, ".cursor", "local-only.txt"), "marker-cursor\n")

	baks, err := Restore(archive, profiles, RestoreOptions{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(baks) != 2 {
		t.Fatalf("bak paths: %v", baks)
	}

	grokBak := bakWithPrefix(t, baks, ".grok.bak-")
	cursorBak := bakWithPrefix(t, baks, ".cursor.bak-")
	if bakStampOf(t, grokBak) != bakStampOf(t, cursorBak) {
		t.Fatalf("stamps differ: %s vs %s", grokBak, cursorBak)
	}
	if filepath.Dir(grokBak) != home || filepath.Dir(cursorBak) != home {
		t.Fatalf("bak siblings not next to roots: %v", baks)
	}

	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
	assertFile(t, filepath.Join(home, ".cursor", "mcp.json"), "new-cursor\n")
	assertAbsent(t, filepath.Join(home, ".grok", "sessions", "keep"))
	assertAbsent(t, filepath.Join(home, ".cursor", "local-only.txt"))
	assertFile(t, filepath.Join(grokBak, "config.toml"), "old-grok\n")
	assertFile(t, filepath.Join(grokBak, "sessions", "keep"), "marker-grok\n")
	assertFile(t, filepath.Join(cursorBak, "mcp.json"), "old-cursor\n")
	assertFile(t, filepath.Join(cursorBak, "local-only.txt"), "marker-cursor\n")
}

func TestRestoreSkipsMissingRoot(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, ".grok", "config.toml"), "new-grok\n")
	writeFile(t, filepath.Join(src, ".cursor", "mcp.json"), "new-cursor\n")

	profiles := mustProfiles(t, "grok-build", "cursor")
	archive := mustBackup(t, profiles, src)

	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".cursor", "mcp.json"), "old-cursor\n")

	baks, err := Restore(archive, profiles, RestoreOptions{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(baks) != 1 {
		t.Fatalf("bak paths: %v", baks)
	}
	cursorBak := bakWithPrefix(t, baks, ".cursor.bak-")
	assertFile(t, filepath.Join(cursorBak, "mcp.json"), "old-cursor\n")
	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
	assertFile(t, filepath.Join(home, ".cursor", "mcp.json"), "new-cursor\n")
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".grok.bak-") {
			t.Fatalf("missing root was bak'd: %s", e.Name())
		}
	}
}

func TestRestoreNoBakLeavesTreeInPlace(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, ".grok", "config.toml"), "new-grok\n")

	profiles := mustProfiles(t, "grok-build")
	archive := mustBackup(t, profiles, src)

	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".grok", "config.toml"), "old-grok\n")
	writeFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker\n")

	baks, err := Restore(archive, profiles, RestoreOptions{Home: home, NoBak: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(baks) != 0 {
		t.Fatalf("bak paths: %v", baks)
	}
	assertNoBakSiblings(t, home)
	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
	assertFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker\n")
}

func TestRestoreBakCollisionSuffix(t *testing.T) {
	prev := timeNow
	timeNow = func() time.Time { return time.Date(2026, 12, 7, 17, 40, 0, 0, time.UTC) }
	t.Cleanup(func() { timeNow = prev })

	src := t.TempDir()
	writeFile(t, filepath.Join(src, ".grok", "config.toml"), "new-grok\n")
	profiles := mustProfiles(t, "grok-build")
	archive := mustBackup(t, profiles, src)

	home := t.TempDir()
	stamp := "20261207-174000"
	for i, body := range []string{"old-1\n", "old-2\n", "old-3\n"} {
		writeFile(t, filepath.Join(home, ".grok", "config.toml"), body)
		marker := fmt.Sprintf("marker-%d\n", i+1)
		writeFile(t, filepath.Join(home, ".grok", "sessions", "keep"), marker)

		baks, err := Restore(archive, profiles, RestoreOptions{Home: home})
		if err != nil {
			t.Fatal(err)
		}
		if len(baks) != 1 {
			t.Fatalf("restore %d bak paths: %v", i+1, baks)
		}
		want := filepath.Join(home, ".grok.bak-"+stamp)
		if i > 0 {
			want = fmt.Sprintf("%s-%d", want, i+1)
		}
		if baks[0] != want {
			t.Fatalf("restore %d bak: got %s want %s", i+1, baks[0], want)
		}
		assertFile(t, filepath.Join(want, "config.toml"), body)
		assertFile(t, filepath.Join(want, "sessions", "keep"), marker)
	}

	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
	assertAbsent(t, filepath.Join(home, ".grok", "sessions", "keep"))
	assertFile(t, filepath.Join(home, ".grok.bak-"+stamp, "sessions", "keep"), "marker-1\n")
	assertFile(t, filepath.Join(home, ".grok.bak-"+stamp+"-2", "sessions", "keep"), "marker-2\n")
	assertFile(t, filepath.Join(home, ".grok.bak-"+stamp+"-3", "sessions", "keep"), "marker-3\n")
}

func mustProfiles(t *testing.T, ids ...profile.ProfileID) []profile.Profile {
	t.Helper()
	reg, err := profile.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := reg.Resolve(profile.ResolveOptions{Profiles: ids})
	if err != nil {
		t.Fatal(err)
	}
	return profiles
}

func mustBackup(t *testing.T, profiles []profile.Profile, home string) string {
	t.Helper()
	archive, err := Backup(profiles, BackupOptions{DestDir: t.TempDir(), Home: home})
	if err != nil {
		t.Fatal(err)
	}
	return archive
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertFile(t *testing.T, path, body string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(got) != body {
		t.Fatalf("%s: got %q want %q", path, got, body)
	}
}

func assertAbsent(t *testing.T, path string) {
	t.Helper()
	_, err := os.Stat(path)
	if err == nil {
		t.Fatalf("expected absent: %s", path)
	}
	if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func assertNoBakSiblings(t *testing.T, home string) {
	t.Helper()
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".bak-") || strings.Contains(e.Name(), ".new-") {
			t.Fatalf("unexpected sibling %s", e.Name())
		}
	}
}

func bakWithPrefix(t *testing.T, paths []string, prefix string) string {
	t.Helper()
	var hit string
	for _, p := range paths {
		if strings.HasPrefix(filepath.Base(p), prefix) {
			if hit != "" {
				t.Fatalf("two baks with prefix %s: %v", prefix, paths)
			}
			hit = p
		}
	}
	if hit == "" {
		t.Fatalf("no bak with prefix %s in %v", prefix, paths)
	}
	return hit
}

func bakStampOf(t *testing.T, path string) string {
	t.Helper()
	base := filepath.Base(path)
	i := strings.Index(base, ".bak-")
	if i < 0 {
		t.Fatalf("not a bak path: %s", path)
	}
	return base[i+len(".bak-"):]
}

func TestManifestProfilesReadsArchive(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, ".grok", "config.toml"), "g\n")
	writeFile(t, filepath.Join(src, ".cursor", "mcp.json"), "{}\n")
	profiles := mustProfiles(t, "grok-build", "cursor")
	archive := mustBackup(t, profiles, src)

	ids, err := ManifestProfiles(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != "grok-build" || ids[1] != "cursor" {
		t.Fatalf("ids: %#v", ids)
	}
}

func TestExtractTarGzRejectsPathEscape(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "evil.tar.gz")
	if err := writeEvilTarGz(archive, "../escape.txt", "pwned\n"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "out")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	err := extractTarGz(archive, dest)
	if err == nil {
		t.Fatal("expected path escape error")
	}
	assertAbsent(t, filepath.Join(dir, "escape.txt"))
}

func TestRestoreBuildFailureLeavesLiveRoot(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".grok", "config.toml"), "live\n")
	writeFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker\n")

	// Profile path is a file → copyIncluded fails while building .new-* before bak.
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "grok-build"), "not-a-dir\n")
	profiles := mustProfiles(t, "grok-build")
	_, err := Restore(src, profiles, RestoreOptions{Home: home})
	if err == nil {
		t.Fatal("expected error")
	}
	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "live\n")
	assertFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker\n")
	assertNoBakSiblings(t, home)
}

func writeEvilTarGz(path, name, body string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()
	hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err = tw.Write([]byte(body))
	return err
}

func TestBackupPreservesSkillDirSymlink(t *testing.T) {
	home := t.TempDir()
	dest := t.TempDir()
	target := t.TempDir()
	_ = os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("skill\n"), 0o644)

	grok := filepath.Join(home, ".grok")
	_ = os.MkdirAll(filepath.Join(grok, "skills"), 0o755)
	_ = os.WriteFile(filepath.Join(grok, "config.toml"), []byte("x=1\n"), 0o644)
	if err := os.Symlink(target, filepath.Join(grok, "skills", "architect")); err != nil {
		t.Fatal(err)
	}

	reg, err := profile.LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := reg.Resolve(profile.ResolveOptions{
		Profiles: []profile.ProfileID{"grok-build"},
		Home:     home,
	})
	if err != nil {
		t.Fatal(err)
	}

	archive, err := Backup(profiles, BackupOptions{DestDir: dest, Home: home})
	if err != nil {
		t.Fatal(err)
	}

	home2 := t.TempDir()
	if _, err := Restore(archive, profiles, RestoreOptions{Home: home2}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home2, ".grok", "skills", "architect")
	got, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if got != target {
		t.Fatalf("symlink target: got %q want %q", got, target)
	}
}
