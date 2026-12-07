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

Restore renames an existing profile root to `<basename>.bak-<stamp>` before copying files into a fresh root. The stamp format is `20060102-150405`, once per call. A sibling name that already exists gets `-2`, then `-3`. A missing root is created and is not renamed. `--no-bak` copies into the existing root.
- `grokbuildpack profiles list`
- `grokbuildpack version`

Archive layout: `grokbuildpack-<stamp>/` with per-profile subdirs and `MANIFEST.json`.

## Non-goals (v1)

- Auto plugin install (config lists names; user reinstalls)
- Backing up sessions, auth, binaries, caches
- Backing up `~/.agents` or any path that is not `~/.grok` / `~/.cursor`
