// Package pack implements backup and restore of agent config homes.
//
// Backup writes a stamped tar.gz under WorkDir.Tmp by default (~/.bgb/tmp).
// Restore overlays archive paths onto live roots and, unless disabled, copies
// each existing root into WorkDir.Bak (~/.bgb/bak) first.
package pack

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/paulpham157/bgb/internal/fsutil"
	"github.com/paulpham157/bgb/internal/profile"
)

const Version = "0.2.1"

// timeNow is the clock for restore bak stamps. Tests pin it to force a name collision.
var timeNow = time.Now

type Manifest struct {
	Version  string    `json:"version"`
	Stamp    string    `json:"stamp"`
	Host     string    `json:"host"`
	Profiles []string  `json:"profiles"`
	Created  time.Time `json:"created"`
}

// SymlinkMode selects how backup stores symlinks.
// The zero value materializes targets as regular files and directories.
type SymlinkMode string

const (
	SymlinkMaterialize SymlinkMode = "materialize" // default
	SymlinkPreserve    SymlinkMode = "preserve"
)

// WorkDir is bgb's workspace under the user home.
type WorkDir struct {
	Root string // $HOME/.bgb
	Bak  string // $HOME/.bgb/bak
	Tmp  string // $HOME/.bgb/tmp
}

// ResolveWorkDir maps home to the bgb workspace.
// An empty home uses the current user home.
func ResolveWorkDir(home string) (WorkDir, error) {
	h, err := homeDir(home)
	if err != nil {
		return WorkDir{}, err
	}
	root := filepath.Join(h, ".bgb")
	return WorkDir{
		Root: root,
		Bak:  filepath.Join(root, "bak"),
		Tmp:  filepath.Join(root, "tmp"),
	}, nil
}

type BackupOptions struct {
	DestDir  string
	KeepDir  bool
	Home     string // optional HOME override for ~/ expansion
	Symlinks SymlinkMode
}

// Backup packs resolved profiles into DestDir/grokbuildpack-<stamp>.tar.gz.
// An empty DestDir uses ResolveWorkDir(Home).Tmp.
func Backup(profiles []profile.Profile, opt BackupOptions) (archivePath string, err error) {
	if opt.DestDir == "" {
		wd, err := ResolveWorkDir(opt.Home)
		if err != nil {
			return "", err
		}
		opt.DestDir = wd.Tmp
	}
	if err := os.MkdirAll(opt.DestDir, 0o755); err != nil {
		return "", err
	}

	stamp := time.Now().Format("20060102-150405")
	name := "grokbuildpack-" + stamp
	stage := filepath.Join(opt.DestDir, name)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return "", err
	}
	defer func() {
		if !opt.KeepDir {
			_ = os.RemoveAll(stage)
		}
	}()

	ids := make([]string, 0, len(profiles))
	for _, p := range profiles {
		ids = append(ids, string(p.ID))
		destProf := filepath.Join(stage, string(p.ID))
		if err := os.MkdirAll(destProf, 0o755); err != nil {
			return "", err
		}
		for _, rootPat := range p.Roots {
			root, err := expand(rootPat, opt.Home)
			if err != nil {
				return "", err
			}
			if err := copyIncluded(root, destProf, p.Include, opt.Symlinks); err != nil {
				return "", fmt.Errorf("profile %s root %s: %w", p.ID, root, err)
			}
		}
	}

	host, _ := os.Hostname()
	man := Manifest{
		Version:  Version,
		Stamp:    stamp,
		Host:     host,
		Profiles: ids,
		Created:  time.Now().UTC(),
	}
	mb, _ := json.MarshalIndent(man, "", "  ")
	if err := os.WriteFile(filepath.Join(stage, "MANIFEST.json"), mb, 0o644); err != nil {
		return "", err
	}

	archivePath = filepath.Join(opt.DestDir, name+".tar.gz")
	if err := writeTarGz(archivePath, opt.DestDir, name); err != nil {
		return "", err
	}
	return archivePath, nil
}

type RestoreOptions struct {
	Home   string
	NoBak  bool
	BakDir string // empty uses ResolveWorkDir(Home).Bak
}

// ManifestProfiles returns profile ids recorded in the archive MANIFEST.json.
// If the manifest is missing, it lists immediate subdirectories of the unpacked root
// (skipping names that look like bak/new siblings is not needed here; only profile dirs).
func ManifestProfiles(src string) ([]string, error) {
	dir, cleanup, err := resolveSource(src)
	if err != nil {
		return nil, err
	}
	if cleanup != nil {
		defer cleanup()
	}
	b, err := os.ReadFile(filepath.Join(dir, "MANIFEST.json"))
	if err == nil {
		var man Manifest
		if err := json.Unmarshal(b, &man); err != nil {
			return nil, fmt.Errorf("MANIFEST.json: %w", err)
		}
		if len(man.Profiles) > 0 {
			return man.Profiles, nil
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "" && !strings.HasPrefix(e.Name(), ".") {
			ids = append(ids, e.Name())
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("archive has no MANIFEST profiles and no profile dirs")
	}
	return ids, nil
}

// Restore unpacks an archive or directory into profile roots.
// Only paths matching the profile include list are written. Everything else
// already in the root (binaries, sessions, auth, caches) stays put.
// With bak (default), copy the live root to BakDir as "<base>.bak-<stamp>"
// (default ~/.bgb/bak), then overlay included paths onto the live root.
// A taken name gets a -2, -3 suffix. A failure while copying the bak leaves
// the live root untouched. bakPaths lists the bak copies.
// NoBak overlays without that copy.
func Restore(src string, profiles []profile.Profile, opt RestoreOptions) (bakPaths []string, err error) {
	dir, cleanup, err := resolveSource(src)
	if err != nil {
		return nil, err
	}
	if cleanup != nil {
		defer cleanup()
	}

	stamp := timeNow().Format("20060102-150405")
	bakDir := opt.BakDir
	if !opt.NoBak && bakDir == "" {
		wd, err := ResolveWorkDir(opt.Home)
		if err != nil {
			return nil, err
		}
		bakDir = wd.Bak
	}

	for _, p := range profiles {
		srcProf := filepath.Join(dir, string(p.ID))
		if _, err := os.Stat(srcProf); err != nil {
			// If single-profile legacy layout without subdir, allow flat tree for one profile.
			if len(profiles) == 1 {
				srcProf = dir
			} else {
				return bakPaths, fmt.Errorf("archive missing profile dir %q", p.ID)
			}
		}
		for _, rootPat := range p.Roots {
			root, err := expand(rootPat, opt.Home)
			if err != nil {
				return bakPaths, err
			}
			if !opt.NoBak {
				bak, err := copyRootAside(root, bakDir, stamp)
				if err != nil {
					return bakPaths, fmt.Errorf("bak %s: %w", root, err)
				}
				if bak != "" {
					bakPaths = append(bakPaths, bak)
				}
			}
			if err := os.MkdirAll(root, 0o755); err != nil {
				return bakPaths, err
			}
			if err := copyIncluded(srcProf, root, p.Include, SymlinkPreserve); err != nil {
				return bakPaths, fmt.Errorf("restore %s → %s: %w", p.ID, root, err)
			}
		}
	}
	return bakPaths, nil
}

// copyRootAside copies root into bakDir when the path exists.
// The live root stays in place so paths outside the include list survive restore.
// A missing path returns "" so the caller creates a fresh root.
func copyRootAside(root, bakDir, stamp string) (string, error) {
	if _, err := os.Lstat(root); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	if err := os.MkdirAll(bakDir, 0o755); err != nil {
		return "", err
	}
	dest, err := uniqueInDir(bakDir, filepath.Base(root), "bak-"+stamp)
	if err != nil {
		return "", err
	}
	if err := copyTree(root, dest); err != nil {
		_ = os.RemoveAll(dest)
		return "", err
	}
	return dest, nil
}

func copyTree(src, dest string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return copySymlink(src, dest)
	}
	if !info.IsDir() {
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return copyFile(src, dest)
	}
	if err := os.MkdirAll(dest, info.Mode().Perm()); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		out := filepath.Join(dest, rel)
		if d.Type()&os.ModeSymlink != 0 {
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			return copySymlink(path, out)
		}
		if d.IsDir() {
			st, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(out, st.Mode().Perm())
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return copyFile(path, out)
	})
}

// uniqueInDir returns dir/<base>.<kind>, or the same name with a -2, -3 suffix when taken.
func uniqueInDir(dir, base, kind string) (string, error) {
	prefix := base + "." + kind
	for n := 1; n < 10000; n++ {
		name := prefix
		if n > 1 {
			name = fmt.Sprintf("%s-%d", prefix, n)
		}
		dest := filepath.Join(dir, name)
		if _, err := os.Lstat(dest); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", err
		}
		return dest, nil
	}
	return "", fmt.Errorf("no free name for %s in %s", base, dir)
}

func copyIncluded(srcRoot, destRoot string, includes []string, links SymlinkMode) error {
	info, err := os.Stat(srcRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("not a directory: %s", srcRoot)
	}

	return filepath.WalkDir(srcRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := fsutil.RelSlash(srcRoot, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		// Real directories are walked; symlink-to-dir is a leaf entry (WalkDir does not follow).
		if d.IsDir() {
			return nil
		}
		if !fsutil.MatchInclude(rel, includes) {
			return nil
		}
		dest := filepath.Join(destRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return copyPath(path, dest, d.Type(), links)
	})
}

func copyPath(src, dest string, mode os.FileMode, links SymlinkMode) error {
	if mode&os.ModeSymlink == 0 {
		return copyFile(src, dest)
	}
	if links == SymlinkPreserve {
		return copySymlink(src, dest)
	}
	return materializeSymlink(src, dest)
}

func copySymlink(src, dest string) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	_ = os.Remove(dest)
	return os.Symlink(target, dest)
}

func materializeSymlink(src, dest string) error {
	return materializeFollow(src, dest, map[string]struct{}{})
}

func materializeFollow(src, dest string, stack map[string]struct{}) error {
	info, err := os.Stat(src)
	if err != nil {
		return warnSkipSymlink(err, src)
	}
	if !info.IsDir() {
		return copyFile(src, dest)
	}
	real, err := filepath.EvalSymlinks(src)
	if err != nil {
		return warnSkipSymlink(err, src)
	}
	real = filepath.Clean(real)
	if _, ok := stack[real]; ok {
		fmt.Fprintf(os.Stderr, "warning: skip symlink cycle %s\n", src)
		return nil
	}
	stack[real] = struct{}{}
	defer delete(stack, real)

	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	return filepath.WalkDir(real, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(real, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		out := filepath.Join(dest, rel)
		if d.Type()&os.ModeSymlink != 0 {
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			return materializeFollow(path, out, stack)
		}
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return copyFile(path, out)
	})
}

func warnSkipSymlink(err error, path string) error {
	if os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "warning: skip broken symlink %s\n", path)
		return nil
	}
	if errors.Is(err, syscall.ELOOP) {
		fmt.Fprintf(os.Stderr, "warning: skip symlink cycle %s\n", path)
		return nil
	}
	return err
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	if st.IsDir() {
		return fmt.Errorf("refusing to copy directory as file: %s", src)
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, st.Mode().Perm())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func writeTarGz(archivePath, parent, name string) error {
	f, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()

	root := filepath.Join(parent, name)
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(parent, path)
		if err != nil {
			return err
		}
		link := ""
		if info.Mode()&os.ModeSymlink != 0 {
			link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		}
		hdr, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		rf, err := os.Open(path)
		if err != nil {
			return err
		}
		defer rf.Close()
		_, err = io.Copy(tw, rf)
		return err
	})
}

func resolveSource(src string) (dir string, cleanup func(), err error) {
	st, err := os.Stat(src)
	if err != nil {
		return "", nil, err
	}
	if st.IsDir() {
		// Prefer dir that contains MANIFEST.json or a profile subdir.
		return src, nil, nil
	}
	if filepath.Ext(src) == ".gz" || hasSuffix(src, ".tar.gz") {
		tmp, err := os.MkdirTemp("", "grokbuildpack-restore-*")
		if err != nil {
			return "", nil, err
		}
		cleanup = func() { _ = os.RemoveAll(tmp) }
		if err := extractTarGz(src, tmp); err != nil {
			cleanup()
			return "", nil, err
		}
		entries, err := os.ReadDir(tmp)
		if err != nil {
			cleanup()
			return "", nil, err
		}
		if len(entries) == 1 && entries[0].IsDir() {
			return filepath.Join(tmp, entries[0].Name()), cleanup, nil
		}
		return tmp, cleanup, nil
	}
	return "", nil, fmt.Errorf("expected .tar.gz or directory: %s", src)
}

func extractTarGz(archive, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	destClean := filepath.Clean(dest)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := containedPath(destClean, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(hdr.Linkname, target); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode).Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			out.Close()
		}
	}
}

// containedPath joins dest with a tar entry name and rejects path escape.
func containedPath(destClean, name string) (string, error) {
	if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(filepath.FromSlash(name), string(os.PathSeparator)) {
		return "", fmt.Errorf("refusing absolute tar path %q", name)
	}
	target := filepath.Clean(filepath.Join(destClean, filepath.FromSlash(name)))
	sep := string(os.PathSeparator)
	if target != destClean && !strings.HasPrefix(target, destClean+sep) {
		return "", fmt.Errorf("refusing path escape %q", name)
	}
	return target, nil
}

func expand(p, home string) (string, error) {
	if home != "" {
		if p == "~" {
			return home, nil
		}
		if len(p) >= 2 && p[0] == '~' && p[1] == '/' {
			return filepath.Join(home, p[2:]), nil
		}
	}
	return fsutil.ExpandHome(p)
}

func homeDir(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	return os.UserHomeDir()
}

func hasSuffix(s, suf string) bool {
	return len(s) >= len(suf) && s[len(s)-len(suf):] == suf
}
