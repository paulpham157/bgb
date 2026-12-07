# bgb architecture

Binary name: `bgb` (**b**ackup **g**rok **b**uild). Module/repo: `github.com/paulpham157/bgb`. License: MIT.

## Why

Share Grok Build and Cursor agent config, skills, and workflows across your own machines or with coworkers without packaging into the Cursor or X marketplaces.

Grok and Cursor config lives under `~/.grok` and/or `~/.cursor`. CLI names (`grok`, `grok-build`, `cursor-agent`, `agent`) are binaries, not config homes. A single hard-coded `GROK_HOME` no longer fits.

## Shape

Embedded `Profile` / `Preset` registry. CLI resolves which roots to pack. Pure Go archive (tar+gzip). Optional `--registry FILE` overrides embed for tests.

```
Profile  { id, roots[], include[] }
Preset   { id → [profile id] }
auto     detect ~/.grok/config.toml → grok-build, else ~/.cursor/mcp.json → cursor, else grok-build
```

## Workspace

bgb keeps its own files under `~/.bgb`.

- `~/.bgb/tmp` is the archive directory when `--dest` is empty. The file name is `grokbuildpack-<stamp>.tar.gz`. Staging for that archive is created in the same directory.
- `~/.bgb/bak` holds a copy of each existing profile root before restore writes over it. The copy is named `<basename>.bak-<stamp>`. A taken name gets a numeric suffix, starting at `-2`. For example, `~/.grok` is copied to `~/.bgb/bak/.grok.bak-<stamp>`.

## Commands

- `bgb backup [--profile ID]... [--preset ID] [--dest DIR] [--keep-dir] [--preserve-symlinks]`
- `bgb restore <archive-or-dir> [--no-bak] ...`
- `bgb profiles list`
- `bgb version`

Restore without `--profile` or `--preset` uses profile ids from `MANIFEST.json`. Unknown ids are skipped. Restore writes a bak copy unless `--no-bak` is set. The copy lands under `~/.bgb/bak`. Restore then overlays included paths onto the live root. Paths outside the include list stay in place. Binaries, sessions, and auth remain. A failure while copying the bak leaves the live root untouched. Tar extract rejects a path that escapes the unpack directory.

Archive layout: `grokbuildpack-<stamp>/` with per-profile subdirs and `MANIFEST.json` (prefix kept for compatibility).

## Symlinks

`BackupOptions.Symlinks` has type `SymlinkMode`. The zero value is materialize.

Materialize writes the target's bytes into the stage at the link's relative path. A directory target is walked into real files and directories. Nested links use the same rules. Backup skips a resolved directory path that is already on the walk stack. A broken link is skipped. Backup prints one `warning:` line to stderr and continues. Those paths are regular files or directories in the archive, not symlink entries.

`SymlinkPreserve` is the `--preserve-symlinks` flag. Backup stores the link path with `Readlink` and `os.Symlink`.

Restore copies the archive entries as stored. It does not follow links again.

## Non-goals

- Auto plugin install (config lists names; user reinstalls)
- Backing up sessions, auth, binaries, caches
- Backing up `~/.agents` or any path that is not `~/.grok` or `~/.cursor`
- Migrating old archives out of `~/Backups`
