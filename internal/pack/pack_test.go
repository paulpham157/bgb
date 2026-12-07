package pack

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paulpham157/bgb/internal/profile"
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

	// Restore into a fresh home. Nothing to copy aside.
	home2 := t.TempDir()
	baks, err := Restore(archive, profiles, RestoreOptions{Home: home2})
	if err != nil {
		t.Fatal(err)
	}
	if len(baks) != 0 {
		t.Fatalf("fresh home bak paths: %v", baks)
	}
	assertNoBakSiblings(t, home2)
	assertAbsent(t, filepath.Join(home2, ".bgb", "bak"))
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
	bakRoot := filepath.Join(home, ".bgb", "bak")
	if filepath.Dir(grokBak) != bakRoot || filepath.Dir(cursorBak) != bakRoot {
		t.Fatalf("bak dir: %v", baks)
	}
	assertNoBakSiblings(t, home)

	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
	assertFile(t, filepath.Join(home, ".cursor", "mcp.json"), "new-cursor\n")
	assertFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker-grok\n")
	assertFile(t, filepath.Join(home, ".cursor", "local-only.txt"), "marker-cursor\n")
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
	if filepath.Dir(cursorBak) != filepath.Join(home, ".bgb", "bak") {
		t.Fatalf("bak dir: %s", cursorBak)
	}
	assertFile(t, filepath.Join(cursorBak, "mcp.json"), "old-cursor\n")
	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
	assertFile(t, filepath.Join(home, ".cursor", "mcp.json"), "new-cursor\n")
	assertNoBakSiblings(t, home)
	bakEntries, err := os.ReadDir(filepath.Dir(cursorBak))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range bakEntries {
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
	assertAbsent(t, filepath.Join(home, ".bgb", "bak"))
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
		want := filepath.Join(home, ".bgb", "bak", ".grok.bak-"+stamp)
		if i > 0 {
			want = fmt.Sprintf("%s-%d", want, i+1)
		}
		if baks[0] != want {
			t.Fatalf("restore %d bak: got %s want %s", i+1, baks[0], want)
		}
		assertFile(t, filepath.Join(want, "config.toml"), body)
		assertFile(t, filepath.Join(want, "sessions", "keep"), marker)
	}

	bakRoot := filepath.Join(home, ".bgb", "bak")
	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
	assertFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker-3\n")
	assertFile(t, filepath.Join(bakRoot, ".grok.bak-"+stamp, "sessions", "keep"), "marker-1\n")
	assertFile(t, filepath.Join(bakRoot, ".grok.bak-"+stamp+"-2", "sessions", "keep"), "marker-2\n")
	assertFile(t, filepath.Join(bakRoot, ".grok.bak-"+stamp+"-3", "sessions", "keep"), "marker-3\n")
	assertNoBakSiblings(t, home)
}

func TestBackupEmptyDestUsesWorkDirTmp(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".grok", "config.toml"), "x=1\n")
	profiles := mustProfiles(t, "grok-build")

	archive, err := Backup(profiles, BackupOptions{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(home, ".bgb", "tmp")
	if filepath.Dir(archive) != wantDir {
		t.Fatalf("archive dir: got %s want %s", filepath.Dir(archive), wantDir)
	}
	if _, err := os.Stat(archive); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreBakDirOverride(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, ".grok", "config.toml"), "new-grok\n")
	profiles := mustProfiles(t, "grok-build")
	archive := mustBackup(t, profiles, src)

	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".grok", "config.toml"), "old-grok\n")
	bakDir := t.TempDir()

	baks, err := Restore(archive, profiles, RestoreOptions{Home: home, BakDir: bakDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(baks) != 1 {
		t.Fatalf("bak paths: %v", baks)
	}
	if filepath.Dir(baks[0]) != bakDir {
		t.Fatalf("bak dir: got %s want %s", filepath.Dir(baks[0]), bakDir)
	}
	if !strings.HasPrefix(filepath.Base(baks[0]), ".grok.bak-") {
		t.Fatalf("bak name: %s", baks[0])
	}
	assertAbsent(t, filepath.Join(home, ".bgb", "bak"))
	assertNoBakSiblings(t, home)
	assertFile(t, filepath.Join(baks[0], "config.toml"), "old-grok\n")
	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "new-grok\n")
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
		if strings.Contains(e.Name(), ".bak-") {
			t.Fatalf("unexpected bak next to roots: %s", e.Name())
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

	// Profile path is a file → copyIncluded fails after the bak copy. Live root stays.
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "grok-build"), "not-a-dir\n")
	profiles := mustProfiles(t, "grok-build")
	baks, err := Restore(src, profiles, RestoreOptions{Home: home})
	if err == nil {
		t.Fatal("expected error")
	}
	assertFile(t, filepath.Join(home, ".grok", "config.toml"), "live\n")
	assertFile(t, filepath.Join(home, ".grok", "sessions", "keep"), "marker\n")
	if len(baks) != 1 {
		t.Fatalf("bak paths: %v", baks)
	}
	if filepath.Dir(baks[0]) != filepath.Join(home, ".bgb", "bak") {
		t.Fatalf("bak dir: %s", baks[0])
	}
	assertNoBakSiblings(t, home)
	assertFile(t, filepath.Join(baks[0], "config.toml"), "live\n")
	assertFile(t, filepath.Join(baks[0], "sessions", "keep"), "marker\n")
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

	archive, err := Backup(profiles, BackupOptions{
		DestDir:  dest,
		Home:     home,
		Symlinks: SymlinkPreserve,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertTarKind(t, archive, "/skills/architect", tar.TypeSymlink)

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

func TestBackupMaterializesRelativeFileSymlink(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".grok", "hooks", "real.json"), "{\"a\":1}\n")
	if err := os.Symlink("real.json", filepath.Join(home, ".grok", "hooks", "link.json")); err != nil {
		t.Fatal(err)
	}

	profiles := mustProfiles(t, "grok-build")
	archive := mustBackup(t, profiles, home)
	assertTarKind(t, archive, "/hooks/link.json", tar.TypeReg)
	assertNoTarSymlink(t, archive)

	home2 := t.TempDir()
	if _, err := Restore(archive, profiles, RestoreOptions{Home: home2}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(home2, ".grok", "hooks", "link.json")
	assertRegularFile(t, out, "{\"a\":1}\n")
}

func TestBackupMaterializesExternalDirSymlink(t *testing.T) {
	home := t.TempDir()
	external := t.TempDir()
	writeFile(t, filepath.Join(external, "SKILL.md"), "skill-body\n")
	writeFile(t, filepath.Join(external, "sub", "real.md"), "real\n")
	if err := os.Symlink("sub/real.md", filepath.Join(external, "alias.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(external, "loop")); err != nil {
		t.Fatal(err)
	}

	grok := filepath.Join(home, ".grok")
	if err := os.MkdirAll(filepath.Join(grok, "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(external, filepath.Join(grok, "skills", "architect")); err != nil {
		t.Fatal(err)
	}

	profiles := mustProfiles(t, "grok-build")
	var archive string
	stderr := captureStderr(t, func() {
		archive = mustBackup(t, profiles, home)
	})
	if !strings.Contains(stderr, "symlink cycle") || !strings.Contains(stderr, "loop") {
		t.Fatalf("stderr: %q", stderr)
	}
	assertTarKind(t, archive, "/skills/architect/SKILL.md", tar.TypeReg)
	assertNoTarSymlink(t, archive)

	if err := os.RemoveAll(external); err != nil {
		t.Fatal(err)
	}
	home2 := t.TempDir()
	if _, err := Restore(archive, profiles, RestoreOptions{Home: home2}); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home2, ".grok", "skills", "architect")
	st, err := os.Lstat(root)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		t.Fatal("restored skill dir is still a symlink")
	}
	assertRegularFile(t, filepath.Join(root, "SKILL.md"), "skill-body\n")
	assertRegularFile(t, filepath.Join(root, "alias.md"), "real\n")
	assertRegularFile(t, filepath.Join(root, "sub", "real.md"), "real\n")
	assertAbsent(t, filepath.Join(root, "loop"))
}

func TestBackupSkipsBrokenSymlink(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".grok", "config.toml"), "x=1\n")
	hooks := filepath.Join(home, ".grok", "hooks")
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing.json", filepath.Join(hooks, "gone.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("self.json", filepath.Join(hooks, "self.json")); err != nil {
		t.Fatal(err)
	}

	profiles := mustProfiles(t, "grok-build")
	var archive string
	stderr := captureStderr(t, func() {
		archive = mustBackup(t, profiles, home)
	})
	if !strings.Contains(stderr, "broken symlink") || !strings.Contains(stderr, "gone.json") {
		t.Fatalf("stderr: %q", stderr)
	}
	if !strings.Contains(stderr, "symlink cycle") || !strings.Contains(stderr, "self.json") {
		t.Fatalf("stderr: %q", stderr)
	}
	assertNoTarSuffix(t, archive, "/hooks/gone.json")
	assertNoTarSuffix(t, archive, "/hooks/self.json")

	home2 := t.TempDir()
	if _, err := Restore(archive, profiles, RestoreOptions{Home: home2}); err != nil {
		t.Fatal(err)
	}
	assertFile(t, filepath.Join(home2, ".grok", "config.toml"), "x=1\n")
	assertAbsent(t, filepath.Join(home2, ".grok", "hooks", "gone.json"))
	assertAbsent(t, filepath.Join(home2, ".grok", "hooks", "self.json"))
}

func assertRegularFile(t *testing.T, path, body string) {
	t.Helper()
	st, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Mode().IsRegular() {
		t.Fatalf("%s mode %v", path, st.Mode())
	}
	assertFile(t, path, body)
}

func assertTarKind(t *testing.T, archive, suffix string, kind byte) {
	t.Helper()
	h := tarEntry(t, archive, suffix)
	if h.Typeflag != kind {
		t.Fatalf("%s type %q want %q", h.Name, h.Typeflag, kind)
	}
}

func assertNoTarSymlink(t *testing.T, archive string) {
	t.Helper()
	for _, h := range tarHeaders(t, archive) {
		if h.Typeflag == tar.TypeSymlink {
			t.Fatalf("symlink entry %s", h.Name)
		}
	}
}

func assertNoTarSuffix(t *testing.T, archive, suffix string) {
	t.Helper()
	for _, h := range tarHeaders(t, archive) {
		if strings.HasSuffix(h.Name, suffix) {
			t.Fatalf("unexpected tar entry %s", h.Name)
		}
	}
}

func tarEntry(t *testing.T, archive, suffix string) tar.Header {
	t.Helper()
	for _, h := range tarHeaders(t, archive) {
		if strings.HasSuffix(h.Name, suffix) {
			return h
		}
	}
	t.Fatalf("no tar entry suffix %s", suffix)
	return tar.Header{}
}

func tarHeaders(t *testing.T, archive string) []tar.Header {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var hdrs []tar.Header
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return hdrs
		}
		if err != nil {
			t.Fatal(err)
		}
		hdrs = append(hdrs, *hdr)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = old }()
	fn()
	_ = w.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
