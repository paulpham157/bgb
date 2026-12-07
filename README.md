# grokbuildpack

CLI backup/restore config cho hai home: `~/.grok` (Grok Build) và `~/.cursor` (Cursor legacy).

Binary: **`grokbuildpack`**.

CLI riêng (`grok`, `grok-build`, `cursor-agent`, `agent`) không phải thư mục config và không nằm trong scope tool này.

## Build / cài

```bash
make build          # → bin/grokbuildpack
make install        # → ~/.local/bin/grokbuildpack
make test
```

Yêu cầu: Go 1.22+.

## Lệnh

```bash
grokbuildpack backup
grokbuildpack backup --profile cursor
grokbuildpack backup --preset all-agent-homes --dest ~/Backups
grokbuildpack restore ~/Backups/grokbuildpack-YYYYMMDD-HHMMSS.tar.gz
grokbuildpack restore ~/Backups/grokbuildpack-YYYYMMDD-HHMMSS.tar.gz --no-bak
grokbuildpack profiles list
grokbuildpack version
```

Mặc định (`auto`): có `~/.grok/config.toml` → `grok-build`; không thì `~/.cursor/mcp.json` → `cursor`; không thì `grok-build`.

## Bak khi restore

Nếu root đã có trên đĩa, `restore` đổi tên cả thư mục đó thành sibling cùng thư mục cha. Tên là `<tên>.bak-<YYYYMMDD-HHMMSS>`. Ví dụ `~/.cursor` thành `~/.cursor.bak-20261207-174000`. Sau bước đổi tên, lệnh tạo root mới và copy file nằm trong profile.

Một lần `restore` dùng một mốc thời gian cho mọi root. Khi tên sibling đã tồn tại, lệnh dùng hậu tố `-2`, rồi `-3`.

Root chưa có thì lệnh không tạo bak.

`--no-bak` ghi vào root hiện tại. Lệnh không đổi tên thư mục cũ.

Mỗi đường dẫn bak in ra stdout với tiền tố `bak: `.

| Profile | Root | Ghi chú |
|---|---|---|
| `grok-build` | `~/.grok` | Giống script bash cũ |
| `cursor` | `~/.cursor` | mcp, hooks, skills, rules, … |

Preset: `legacy-cursor` (`cursor`), `all-agent-homes` (`grok-build` + `cursor`), `auto`.

## Có / không

**Có:** file config đã liệt kê trong profile (toml/json, hooks, skills, rules, …).

**Không:** sessions, auth, binaries, cache, `installed-plugins/` (cài lại từ marketplace). Không backup `~/.agents` (không phải config home).

v1 **không** tự `grok plugin install`. Tên plugin vẫn nằm trong `config.toml` nếu bạn backup `grok-build`.

## Script bash cũ

`backup-config.sh` / `restore-config.sh` vẫn chạy cho `~/.grok`. Hướng mới là `grokbuildpack`.

## Secrets

Token dán sẵn trong `mcp.json` / `config.toml` sẽ vào archive. Env như `OPENVIKING_TOKEN` thì không.

## Architecture

Xem `ARCHITECTURE.md`.
