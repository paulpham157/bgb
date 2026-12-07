// Command bgb backs up and restores Grok Build and Cursor agent config
// (~/.grok, ~/.cursor). Use it to sync skills and workflows across your own
// machines or share them with coworkers without marketplace packaging.
//
// Archives default to ~/.bgb/tmp. Restore bak copies land under ~/.bgb/bak.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/paulpham157/bgb/internal/pack"
	"github.com/paulpham157/bgb/internal/profile"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return fmt.Errorf("missing command")
	}
	switch args[0] {
	case "backup":
		return cmdBackup(args[1:])
	case "restore":
		return cmdRestore(args[1:])
	case "profiles":
		return cmdProfiles(args[1:])
	case "version", "-v", "--version":
		fmt.Println(pack.Version)
		return nil
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `bgb — backup grok build: share ~/.grok / ~/.cursor config, skills, and workflows across machines (no marketplace)

Usage:
  bgb backup [--profile ID]... [--preset ID] [--dest DIR] [--keep-dir] [--preserve-symlinks] [--registry FILE]
  bgb restore <archive-or-dir> [--profile ID]... [--preset ID] [--no-bak] [--registry FILE]
  bgb profiles list [--registry FILE]
  bgb version

Profiles: grok-build (~/.grok), cursor (~/.cursor)
Presets:  auto, legacy-cursor, all-agent-homes (grok-build + cursor)

Defaults:
  backup without flags → preset auto (prefer ~/.grok, else ~/.cursor)
  backup writes grokbuildpack-<stamp>.tar.gz under ~/.bgb/tmp unless --dest is set
  backup copies symlink targets as real files; use --preserve-symlinks to keep links
  restore without --profile/--preset → profiles listed in the archive MANIFEST.json
  restore copies each existing root to ~/.bgb/bak/<name>.bak-<stamp>, then overlays included paths; --no-bak skips the copy

Run "bgb backup -h" or "bgb restore -h" for flag details.
`)
}

type commonFlags struct {
	profiles multiFlag
	preset   string
	registry string
	home     string
}

func (c *commonFlags) bind(fs *flag.FlagSet) {
	fs.Var(&c.profiles, "profile", "profile id (repeatable)")
	fs.StringVar(&c.preset, "preset", "", "preset id (auto, legacy-cursor, all-agent-homes); empty on restore uses MANIFEST")
	fs.StringVar(&c.registry, "registry", "", "override profiles JSON path")
	fs.StringVar(&c.home, "home", "", "override home directory (tests)")
}

func (c *commonFlags) load() (profile.Registry, []profile.Profile, error) {
	var (
		reg profile.Registry
		err error
	)
	if c.registry != "" {
		reg, err = profile.LoadFile(c.registry)
	} else {
		reg, err = profile.LoadDefault()
	}
	if err != nil {
		return reg, nil, err
	}
	ids := make([]profile.ProfileID, 0, len(c.profiles))
	for _, p := range c.profiles {
		ids = append(ids, profile.ProfileID(p))
	}
	resolved, err := reg.Resolve(profile.ResolveOptions{
		Profiles: ids,
		Preset:   profile.PresetID(c.preset),
		Home:     c.home,
	})
	return reg, resolved, err
}

func cmdBackup(args []string) error {
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var cf commonFlags
	cf.bind(fs)
	dest := fs.String("dest", "", "directory for the archive (default ~/.bgb/tmp)")
	keep := fs.Bool("keep-dir", false, "keep unpacked staging directory")
	preserveSymlinks := fs.Bool("preserve-symlinks", false, "keep symlinks in the archive (default: copy real file/dir contents)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_, profiles, err := cf.load()
	if err != nil {
		return err
	}
	var links pack.SymlinkMode
	if *preserveSymlinks {
		links = pack.SymlinkPreserve
	}
	path, err := pack.Backup(profiles, pack.BackupOptions{
		DestDir:  *dest,
		KeepDir:  *keep,
		Home:     cf.home,
		Symlinks: links,
	})
	if err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	fmt.Printf("archive: %s (%d bytes)\n", path, st.Size())
	ids := make([]string, 0, len(profiles))
	for _, p := range profiles {
		ids = append(ids, string(p.ID))
	}
	fmt.Printf("profiles: %s\n", strings.Join(ids, ", "))
	return nil
}

func cmdRestore(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var cf commonFlags
	cf.bind(fs)
	noBak := fs.Bool("no-bak", false, "overlay included paths without copying existing roots to ~/.bgb/bak")

	// Accept: restore <archive> [flags]  OR  restore [flags] <archive>
	src := ""
	parseArgs := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		src = args[0]
		parseArgs = args[1:]
	}
	if err := fs.Parse(parseArgs); err != nil {
		return err
	}
	rest := fs.Args()
	switch {
	case src != "" && len(rest) == 0:
		// already set
	case src == "" && len(rest) == 1:
		src = rest[0]
	default:
		return fmt.Errorf("usage: bgb restore <archive-or-dir> [flags]")
	}

	if !filepath.IsAbs(src) {
		if abs, err := filepath.Abs(src); err == nil {
			src = abs
		}
	}

	reg, profiles, skipped, err := resolveRestoreProfiles(cf)
	if err != nil {
		return err
	}
	if len(cf.profiles) == 0 && cf.preset == "" {
		ids, err := pack.ManifestProfiles(src)
		if err != nil {
			return err
		}
		profiles, skipped, err = profilesFromIDs(reg, ids)
		if err != nil {
			return err
		}
	}
	for _, id := range skipped {
		fmt.Fprintf(os.Stderr, "skip unknown profile %q in archive\n", id)
	}
	if len(profiles) == 0 {
		return fmt.Errorf("no known profiles to restore from archive")
	}

	baks, err := pack.Restore(src, profiles, pack.RestoreOptions{
		Home:  cf.home,
		NoBak: *noBak,
	})
	for _, p := range baks {
		fmt.Printf("bak: %s\n", p)
	}
	if err != nil {
		return err
	}
	for _, p := range profiles {
		fmt.Printf("restored profile %s\n", p.ID)
	}
	fmt.Println("note: v1 does not auto-install plugins; reinstall from marketplace if needed")
	return nil
}

func resolveRestoreProfiles(cf commonFlags) (profile.Registry, []profile.Profile, []string, error) {
	var (
		reg profile.Registry
		err error
	)
	if cf.registry != "" {
		reg, err = profile.LoadFile(cf.registry)
	} else {
		reg, err = profile.LoadDefault()
	}
	if err != nil {
		return reg, nil, nil, err
	}
	if len(cf.profiles) == 0 && cf.preset == "" {
		return reg, nil, nil, nil
	}
	_, profiles, err := cf.load()
	return reg, profiles, nil, err
}

func profilesFromIDs(reg profile.Registry, ids []string) ([]profile.Profile, []string, error) {
	out := make([]profile.Profile, 0, len(ids))
	var skipped []string
	seen := map[profile.ProfileID]bool{}
	for _, id := range ids {
		pid := profile.ProfileID(id)
		if seen[pid] {
			continue
		}
		p, ok := reg.Profiles[pid]
		if !ok {
			skipped = append(skipped, id)
			continue
		}
		seen[pid] = true
		out = append(out, p)
	}
	return out, skipped, nil
}

func cmdProfiles(args []string) error {
	if len(args) == 0 || args[0] != "list" {
		return fmt.Errorf("usage: bgb profiles list")
	}
	fs := flag.NewFlagSet("profiles-list", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	registry := fs.String("registry", "", "override profiles JSON path")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	var (
		reg profile.Registry
		err error
	)
	if *registry != "" {
		reg, err = profile.LoadFile(*registry)
	} else {
		reg, err = profile.LoadDefault()
	}
	if err != nil {
		return err
	}
	profiles, presets := reg.ListIDs()
	sort.Strings(profiles)
	sort.Strings(presets)
	fmt.Println("profiles:")
	for _, id := range profiles {
		p := reg.Profiles[profile.ProfileID(id)]
		fmt.Printf("  %s  roots=%v\n", id, p.Roots)
	}
	fmt.Println("presets:")
	for _, id := range presets {
		if id == "auto" {
			fmt.Println("  auto  (detect ~/.grok → grok-build, else ~/.cursor → cursor, else grok-build)")
			continue
		}
		ps := reg.Presets[profile.PresetID(id)]
		parts := make([]string, 0, len(ps.Profiles))
		for _, x := range ps.Profiles {
			parts = append(parts, string(x))
		}
		fmt.Printf("  %s  → %s\n", id, strings.Join(parts, ", "))
	}
	return nil
}

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}
