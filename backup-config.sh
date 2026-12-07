#!/usr/bin/env bash
# Legacy helper: backup Grok Build user config only (no plugins, sessions, auth, binaries).
# Prefer the bgb CLI for cross-machine / coworker sharing. Default dest: ~/.bgb/tmp.
# Usage:
#   ./backup-config.sh
#   ./backup-config.sh ~/.bgb/tmp
#   KEEP_DIR=1 ./backup-config.sh   # also leave unpacked dir

set -euo pipefail

GROK_HOME="${GROK_HOME:-$HOME/.grok}"
BACKUP_ROOT="${1:-$HOME/.bgb/tmp}"
STAMP="$(date +%Y%m%d-%H%M%S)"
NAME="grok-build-config-$STAMP"
DEST="$BACKUP_ROOT/$NAME"
ARCHIVE="$DEST.tar.gz"

if [[ ! -d "$GROK_HOME" ]]; then
  echo "error: Grok home not found: $GROK_HOME" >&2
  exit 1
fi

mkdir -p "$DEST"

# Config only — reinstall plugins from marketplace after restore.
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
  "$GROK_HOME/" "$DEST/"

# Record restore hints.
if [[ -f "$GROK_HOME/config.toml" ]]; then
  {
    echo "# Restore this backup with:"
    echo "#   ~/.grok/scripts/restore-config.sh $ARCHIVE"
    echo "# Or (skip plugin reinstall):"
    echo "#   SKIP_PLUGINS=1 ~/.grok/scripts/restore-config.sh $ARCHIVE"
    echo "# Plugins come from [plugins].enabled in config.toml via marketplace."
    echo "# Backup created: $STAMP"
    echo "# Host: $(scutil --get ComputerName 2>/dev/null || hostname)"
  } >"$DEST/RESTORE.txt"
fi

tar -C "$BACKUP_ROOT" -czf "$ARCHIVE" "$NAME"

bytes="$(wc -c <"$ARCHIVE" | tr -d ' ')"
echo "archive: $ARCHIVE ($bytes bytes)"

if [[ "${KEEP_DIR:-0}" != "1" ]]; then
  rm -rf "$DEST"
else
  echo "dir:     $DEST"
fi
