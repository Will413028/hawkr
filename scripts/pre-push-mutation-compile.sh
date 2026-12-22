#!/usr/bin/env bash
set -euo pipefail

if ! command -v go >/dev/null 2>&1; then
  echo "go 沒有安裝，略過 mutant 編譯檢查（CI 的 mutation job 仍會擋）" >&2
  exit 0
fi

to="${PRE_COMMIT_TO_REF:-HEAD}"
from="${PRE_COMMIT_FROM_REF:-}"
if [[ -z "$from" || "$from" =~ ^0+$ ]]; then
  from="$(git merge-base origin/dev "$to")"
fi

exec python3 scripts/mutation/run.py --compile --changed-since "$from" "$@"
