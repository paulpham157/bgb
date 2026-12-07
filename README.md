# bgb

CLI backup/restore config cho hai home: `~/.grok` (Grok Build) và `~/.cursor` (Cursor legacy).

Binary: **`bgb`**. Repo: https://github.com/paulpham157/bgb

CLI riêng (`grok`, `grok-build`, `cursor-agent`, `agent`) không phải thư mục config và không nằm trong scope tool này.

## Cài

```bash
# từ release (khuyến nghị)
# tải asset phù hợp từ https://github.com/paulpham157/bgb/releases

go install github.com/paulpham157/bgb/cmd/bgb@latest

make build          # → bin/bgb
make install        # → ~/.local/bin/bgb
make test
```

Yêu cầu: Go 1.22+.

## Lệnh

```bash
bgb backup
bgb backup --profile cursor
bgb backup --preset all-agent-homes --dest ~/Backups
bgb backup --preserve-symlinks
bgb restore ~/Backups/grokbuildpack-YYYYMMDD-HHMMSS.tar.gz
bgb restore ~/Backups/grokbuildpack-YYYYMMDD-HHMMSS.tar.gz --no-bak
bgb profiles list
bgb version
```

Tên file archive vẫn là `grokbuildpack-<stamp>.tar.gz` (tương thích bản cũ).

`backup` mặc định (`auto`): có `~/.grok/config.toml` → `grok-build`; không thì `~/.cursor/mcp.json` → `cursor`; không thì `grok-build`.

`restore` không flag: lấy đúng các profile ghi trong `MANIFEST.json` của archive (bỏ qua id không còn trong registry, ví dụ `agents` cũ).

## Bak khi restore

Mặc định `restore` dựng cây mới ở sibling `<tên>.new-<stamp>`, rồi đổi root đang dùng thành `<tên>.bak-<stamp>`, rồi đưa cây mới vào chỗ root. Nếu bước dựng cây mới lỗi, root đang dùng không bị đụng.

Ví dụ `~/.cursor` → `~/.cursor.bak-20261207-174000`. Một lần `restore` dùng một mốc thời gian. Tên đã chiếm thì thêm `-2`, `-3`.

Root chưa có thì không tạo bak.

`--no-bak` ghi đè/overlay vào root hiện tại, không đổi tên.

Mỗi đường dẫn bak in ra stdout với tiền tố `bak: `.

| Profile | Root | Ghi chú |
|---|---|---|
| `grok-build` | `~/.grok` | Giống script bash cũ |
| `cursor` | `~/.cursor` | mcp, hooks, skills, rules, … |

Preset: `legacy-cursor` (`cursor`), `all-agent-homes` (`grok-build` + `cursor`), `auto`.

## Có / không

**Có:** file config đã liệt kê trong profile (toml/json, hooks, skills, rules, …).

Symlink được bung thành file thật trong archive. Symlink thư mục được bung thành cây file. Restore đọc được nội dung dù target gốc đã mất. Symlink gãy bị bỏ qua. `bgb` in một dòng `warning:` ra stderr và backup vẫn xong.

`--preserve-symlinks` giữ nguyên đường dẫn symlink, không chép nội dung.

**Không:** sessions, auth, binaries, cache, `installed-plugins/` (cài lại từ marketplace). Không backup `~/.agents` (không phải config home).

v1 **không** tự `grok plugin install`. Tên plugin vẫn nằm trong `config.toml` nếu bạn backup `grok-build`.

## Script bash cũ

`backup-config.sh` / `restore-config.sh` vẫn chạy cho `~/.grok`. Hướng mới là `bgb`.

## Secrets

Token dán sẵn trong `mcp.json` / `config.toml` sẽ vào archive. Env như `OPENVIKING_TOKEN` thì không.

## Architecture

Xem `ARCHITECTURE.md`.
