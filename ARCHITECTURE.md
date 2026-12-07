# bgb architecture

Binary name: `bgb`. Module/repo: `github.com/paulpham157/bgb`.

## Why

Grok and Cursor merged into Grok Build. Config lives under `~/.grok` and/or `~/.cursor`. CLI names (`grok`, `grok-build`, `cursor-agent`, `agent`) are binaries, not config homes. A single hard-coded `GROK_HOME` no longer fits.

## Shape

Embedded `Profile` / `Preset` registry. CLI resolves which roots to pack. Pure Go archive (tar+gzip). Optional `--registry FILE` overrides embed for tests.

```
Profile  { id, roots[], include[] }
Preset   { id → [profile id] }
auto     detect ~/.grok/config.toml → grok-build, else ~/.cursor/mcp.json → cursor, else grok-build
```

## Commands

- `bgb backup [--profile ID]... [--preset ID] [--dest DIR] [--keep-dir] [--preserve-symlinks]`
- `bgb restore <archive-or-dir> [--no-bak] ...`

Restore without `--profile`/`--preset` uses `MANIFEST.json` profile ids (unknown ids skipped). With bak (default) it copies the live root to `<basename>.bak-<stamp>`, then overlays included paths onto the live root. Paths outside the include list stay in place, so a config restore does not remove binaries, sessions, or auth. A failure while copying the bak leaves the live root untouched. `--no-bak` overlays without that copy. Tar extract rejects path escape outside the unpack directory.
- `bgb profiles list`
- `bgb version`

Archive layout: `grokbuildpack-<stamp>/` with per-profile subdirs and `MANIFEST.json` (prefix kept for compatibility).

## Symlinks

`BackupOptions.Symlinks` has type `SymlinkMode`. The zero value is materialize.

Materialize writes the target's bytes into the stage at the link's relative path. A directory target is walked into real files and directories. Nested links use the same rules. Backup skips a resolved directory path that is already on the walk stack. A broken link is skipped. Backup prints one `warning:` line to stderr and continues. Those paths are regular files or directories in the archive, not symlink entries.

`SymlinkPreserve` is the `--preserve-symlinks` flag. Backup stores the link path with `Readlink` and `os.Symlink`.

Restore copies the archive entries as stored. It does not follow links again.

## Non-goals (v1)

- Auto plugin install (config lists names; user reinstalls)
- Backing up sessions, auth, binaries, caches
- Backing up `~/.agents` or any path that is not `~/.grok` / `~/.cursor`
