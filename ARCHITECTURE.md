# grokbuildpack architecture

Binary name: `grokbuildpack`.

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

- `grokbuildpack backup [--profile ID]... [--preset ID] [--dest DIR] [--keep-dir]`
- `grokbuildpack restore <archive-or-dir> [--no-bak] ...`

Restore without `--profile`/`--preset` uses `MANIFEST.json` profile ids (unknown ids skipped). With bak (default) it builds `<basename>.new-<stamp>`, renames the live root to `<basename>.bak-<stamp>`, then renames the new tree into place so a failed build leaves the live root untouched. `--no-bak` overlays into the existing root. Tar extract rejects path escape outside the unpack directory.
- `grokbuildpack profiles list`
- `grokbuildpack version`

Archive layout: `grokbuildpack-<stamp>/` with per-profile subdirs and `MANIFEST.json`.

## Non-goals (v1)

- Auto plugin install (config lists names; user reinstalls)
- Backing up sessions, auth, binaries, caches
- Backing up `~/.agents` or any path that is not `~/.grok` / `~/.cursor`
