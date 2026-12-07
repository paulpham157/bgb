# bgb

<p align="center">
  <img src="assets/bgb-logo.jpg" alt="bgb logo" width="128" height="128">
</p>

**bgb** = **b**ackup **g**rok **b**uild.

Share Grok Build (and Cursor) agent config across your own machines, or hand skills and workflows to friends and coworkers, without packaging anything into the Cursor or X marketplaces.

Backup packs the config you already keep under `~/.grok` / `~/.cursor` into a portable archive. Restore overlays that archive onto another machine. Tokens that already live in `mcp.json` / `config.toml` travel with the archive, so treat shares like secrets.

License: [MIT](LICENSE). Docs on [pkg.go.dev](https://pkg.go.dev/github.com/paulpham157/bgb).

## Install (no Go required)

```bash
curl -fsSL https://raw.githubusercontent.com/paulpham157/bgb/main/install.sh | bash
```

Installs to `~/.local/bin/bgb`. If the command is missing, add `export PATH="$HOME/.local/bin:$PATH"`.

macOS / Linux (amd64, arm64). Windows: download the `.exe` from [Releases](https://github.com/paulpham157/bgb/releases).

## Quick use

```bash
bgb backup
bgb backup --preset all-agent-homes
bgb restore ~/.bgb/tmp/grokbuildpack-YYYYMMDD-HHMMSS.tar.gz
bgb profiles list
bgb version
```

- **backup** default: preset `auto` (`~/.grok` when `config.toml` exists, otherwise `~/.cursor`). Archives land in `~/.bgb/tmp`. Override with `--dest`. Symlink targets are materialized as real files (`--preserve-symlinks` keeps the links).
- **restore** with no profile flags: uses `MANIFEST.json` in the archive. Existing roots are copied to `~/.bgb/bak/<name>.bak-<stamp>`, then only profile include paths are overlaid. Files outside the profile (binaries, sessions, auth) stay put. `--no-bak` skips the bak copy. Pass an explicit path if an older archive still lives under `~/Backups`; bgb does not migrate those files.
- Archive name stays `grokbuildpack-<stamp>.tar.gz` (compatible with older packs).

| Profile | Root |
|---|---|
| `grok-build` | `~/.grok` |
| `cursor` | `~/.cursor` |

Presets: `auto`, `legacy-cursor`, `all-agent-homes`.

**Included:** config, hooks, skills, rules, and related profile paths.  
**Excluded:** sessions, auth stores, binaries, caches, `installed-plugins/`, `~/.agents`.

Architecture notes: [ARCHITECTURE.md](ARCHITECTURE.md). Legacy bash helpers `backup-config.sh` / `restore-config.sh` still work for `~/.grok` (default output `~/.bgb/tmp`).

---

## Develop

Repo: https://github.com/paulpham157/bgb · Go 1.27+ · current release `v0.2.1`.

```bash
git clone https://github.com/paulpham157/bgb.git
cd bgb
make test
make build          # → bin/bgb
make install        # → ~/.local/bin/bgb

go install github.com/paulpham157/bgb/cmd/bgb@v0.2.1
```
