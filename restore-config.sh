#!/usr/bin/env bash
# Restore Grok Build config from a backup made by backup-config.sh,
# then reinstall plugins listed in config.toml [plugins].enabled.
#
# Usage:
#   ~/.grok/scripts/restore-config.sh ~/.bgb/tmp/grok-build-config-YYYYMMDD-HHMMSS.tar.gz
#   ~/.grok/scripts/restore-config.sh ~/.bgb/tmp/grok-build-config-YYYYMMDD-HHMMSS
#   SKIP_PLUGINS=1 ~/.grok/scripts/restore-config.sh <archive-or-dir>

set -euo pipefail

GROK_HOME="${GROK_HOME:-$HOME/.grok}"
SRC="${1:-}"

if [[ -z "$SRC" ]]; then
  echo "usage: $0 <backup.tar.gz|backup-dir>" >&2
  exit 2
fi

if [[ ! -e "$SRC" ]]; then
  echo "error: not found: $SRC" >&2
  exit 1
fi

TMP=""
cleanup() {
  if [[ -n "$TMP" && -d "$TMP" ]]; then
    rm -rf "$TMP"
  fi
}
trap cleanup EXIT

resolve_dir() {
  local path="$1"
  if [[ -d "$path" ]]; then
    # Accept either the stamped dir itself or a parent containing one entry.
    if [[ -f "$path/config.toml" || -d "$path/skills" || -d "$path/hooks" ]]; then
      echo "$path"
      return
    fi
    local children=("$path"/grok-build-config-*)
    if [[ ${#children[@]} -eq 1 && -d "${children[0]}" ]]; then
      echo "${children[0]}"
      return
    fi
    echo "error: directory does not look like a grok-build-config backup: $path" >&2
    return 1
  fi

  if [[ -f "$path" && "$path" == *.tar.gz ]]; then
    TMP="$(mktemp -d "${TMPDIR:-/tmp}/grok-restore.XXXXXX")"
    tar -C "$TMP" -xzf "$path"
    local roots=("$TMP"/grok-build-config-*)
    if [[ ${#roots[@]} -ne 1 || ! -d "${roots[0]}" ]]; then
      # Fallback: single top-level dir of any name
      roots=("$TMP"/*)
      if [[ ${#roots[@]} -ne 1 || ! -d "${roots[0]}" ]]; then
        echo "error: unexpected archive layout in $path" >&2
        return 1
      fi
    fi
    echo "${roots[0]}"
    return
  fi

  echo "error: expected a .tar.gz or a backup directory: $path" >&2
  return 1
}

DIR="$(resolve_dir "$SRC")"
echo "source: $DIR"
mkdir -p "$GROK_HOME"

# Restore config tree only (same includes as backup).
rsync -a \
  --include='config.toml' \
  --include='trusted_folders.toml' \
  --include='hooks.json' \
  --include='mcp.json' \
  --include='AGENTS.md' \
  --include='.cursorrules' \
  --include='hooks/***' \
  --include='skills/***' \
  --include='agents/***' \
  --include='rules/***' \
  --include='managed-skills/***' \
  --include='workflows/***' \
  --include='commands/***' \
  --include='lsp.json' \
  --exclude='*' \
  "$DIR/" "$GROK_HOME/"

echo "restored config into $GROK_HOME"

if [[ "${SKIP_PLUGINS:-0}" == "1" ]]; then
  echo "SKIP_PLUGINS=1 — not installing plugins"
  exit 0
fi

if ! command -v grok >/dev/null 2>&1; then
  echo "warning: grok not on PATH — config restored, install plugins manually" >&2
  exit 0
fi

# Ensure marketplace sources from restored config are visible, then install enabled plugins.
if grok plugin marketplace list >/dev/null 2>&1; then
  grok plugin marketplace update >/dev/null 2>&1 || true
fi

PLUGINS="$(python3 - <<'PY'
from pathlib import Path
import re
text = Path.home().joinpath(".grok/config.toml").read_text()
# Find [plugins] enabled = [ ... ] list (simple TOML subset)
m = re.search(r'(?ms)^\[plugins\]\s*(.*?)^\[', text + "\n[")
block = m.group(1) if m else ""
em = re.search(r'(?ms)^\s*enabled\s*=\s*\[(.*?)\]', block)
if not em:
    raise SystemExit(0)
body = em.group(1)
for item in re.findall(r'"([^"]+)"|' + r"'([^']+)'", body):
    name = item[0] or item[1]
    if name:
        print(name)
PY
)"

if [[ -z "${PLUGINS}" ]]; then
  echo "no plugins listed in [plugins].enabled"
  exit 0
fi

echo "plugins to install: $(echo "$PLUGINS" | tr '\n' ' ')"

# Already-installed names
INSTALLED="$(grok plugin list --json 2>/dev/null || echo '[]')"

echo "$PLUGINS" | while IFS= read -r name; do
  [[ -z "$name" ]] && continue
  if python3 -c 'import json,sys; names={p.get("name") for p in json.loads(sys.argv[1])}; sys.exit(0 if sys.argv[2] in names else 1)' \
      "$INSTALLED" "$name"; then
    echo "already installed: $name"
    continue
  fi
  echo "installing: $name"
  if ! grok plugin install "$name" --trust; then
    echo "warning: failed to install plugin '$name' (check marketplace / name)" >&2
  fi
done

echo "done"
echo "tip: start a new Grok session (or /plugins → r) so hooks/skills reload"
