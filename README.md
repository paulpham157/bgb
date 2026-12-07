# bgb

Backup / restore config cho `~/.grok` và `~/.cursor`.

## Cài (không cần Go)

```bash
curl -fsSL https://raw.githubusercontent.com/paulpham157/bgb/main/install.sh | bash
```

Cài vào `~/.local/bin/bgb`. Nếu lệnh chưa thấy, thêm `export PATH="$HOME/.local/bin:$PATH"`.

macOS / Linux (amd64, arm64). Windows: tải `.exe` từ [Releases](https://github.com/paulpham157/bgb/releases).

## Dùng nhanh

```bash
bgb backup
bgb backup --preset all-agent-homes
bgb restore ~/.bgb/tmp/grokbuildpack-YYYYMMDD-HHMMSS.tar.gz
bgb profiles list
bgb version
```

- **backup** mặc định: `auto` (`~/.grok` nếu có `config.toml`, không thì `~/.cursor`). Archive ghi vào `~/.bgb/tmp`. Đổi thư mục bằng `--dest`. Symlink được bung thành file thật (`--preserve-symlinks` để giữ link).
- **restore** không flag: theo `MANIFEST.json` trong archive. Root đang có được copy vào `~/.bgb/bak/<tên>.bak-<stamp>`. bgb ghi đè đúng các path trong profile. File ngoài profile (binary, sessions, auth) giữ nguyên. `--no-bak` bỏ bước copy. Truyền đúng đường dẫn nếu archive cũ vẫn nằm trong `~/Backups`. bgb không chuyển các archive đó.
- Tên archive vẫn `grokbuildpack-<stamp>.tar.gz` (tương thích bản cũ).

| Profile | Root |
|---|---|
| `grok-build` | `~/.grok` |
| `cursor` | `~/.cursor` |

Preset: `auto`, `legacy-cursor`, `all-agent-homes`.

**Có:** config/hooks/skills/rules… trong profile.  
**Không:** sessions, auth, binaries, cache, `installed-plugins/`, `~/.agents`.

Token nằm sẵn trong `mcp.json` / `config.toml` sẽ vào archive.

Chi tiết kiến trúc: [ARCHITECTURE.md](ARCHITECTURE.md). Script bash cũ `backup-config.sh` / `restore-config.sh` vẫn dùng được cho `~/.grok` (mặc định ghi vào `~/.bgb/tmp`).

---

## Develop

Repo: https://github.com/paulpham157/bgb · cần Go 1.22+.

```bash
git clone https://github.com/paulpham157/bgb.git
cd bgb
make test
make build          # → bin/bgb
make install        # → ~/.local/bin/bgb

go install github.com/paulpham157/bgb/cmd/bgb@latest
```
