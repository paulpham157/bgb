package pack

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/paulpham157/grokbuildpack/internal/fsutil"
	"github.com/paulpham157/grokbuildpack/internal/profile"
)

const Version = "0.1.2"

// timeNow is the clock for restore bak stamps. Tests pin it to force a name collision.
var timeNow = time.Now

type Manifest struct {
	Version  string    `json:"version"`
	Stamp    string    `json:"stamp"`
	Host     string    `json:"host"`
	Profiles []string  `json:"profiles"`
	Created  time.Time `json:"created"`
}

type BackupOptions struct {
	DestDir string
	KeepDir bool
	Home    string // optional HOME override for ~/ expansion
}

// Backup packs resolved profiles into destDir/grokbuildpack-<stamp>.tar.gz.
func Backup(profiles []profile.Profile, opt BackupOptions) (archivePath string, err error) {
	if opt.DestDir == "" {
		home, err := homeDir(opt.Home)
		if err != nil {
			return "", err
		}
		opt.DestDir = filepath.Join(home, "Backups")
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
			if err := copyIncluded(root, destProf, p.Include); err != nil {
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
	Home  string
	NoBak bool
}

// Restore unpacks archive or directory into profile roots.
// When a root path already exists and NoBak is false, Restore renames that
// directory to a sibling "<base>.bak-<stamp>" before copying. One stamp covers
// the whole call. A taken sibling name gets "-2", then "-3". bakPaths lists
// the siblings created. A missing root is not listed.
func Restore(src string, profiles []profile.Profile, opt RestoreOptions) (bakPaths []string, err error) {
	dir, cleanup, err := resolveSource(src)
	if err != nil {
		return nil, err
	}
	if cleanup != nil {
		defer cleanup()
	}

	var stamp string
	if !opt.NoBak {
		stamp = timeNow().Format("20060102-150405")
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
				bak, err := moveRootAside(root, stamp)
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
			if err := copyIncluded(srcProf, root, p.Include); err != nil {
				return bakPaths, fmt.Errorf("restore %s → %s: %w", p.ID, root, err)
			}
		}
	}
	return bakPaths, nil
}

// moveRootAside renames root to a sibling when the path exists.
// A missing path returns "" so the caller creates a fresh root.
func moveRootAside(root, stamp string) (string, error) {
	if _, err := os.Lstat(root); err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	dir, base := filepath.Dir(root), filepath.Base(root)
	prefix := base + ".bak-" + stamp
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
		if err := os.Rename(root, dest); err != nil {
			if _, stErr := os.Lstat(dest); stErr == nil {
				continue
			}
			return "", err
		}
		return dest, nil
	}
	return "", fmt.Errorf("no free sibling for %s", root)
}

func copyIncluded(srcRoot, destRoot string, includes []string) error {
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
		return copyPath(path, dest, d.Type())
	})
}

func copyPath(src, dest string, mode os.FileMode) error {
	if mode&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		_ = os.Remove(dest)
		return os.Symlink(target, dest)
	}
	return copyFile(src, dest)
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
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dest, filepath.FromSlash(hdr.Name))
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
