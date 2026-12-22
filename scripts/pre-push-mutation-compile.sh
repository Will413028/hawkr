#!/usr/bin/env bash
set -euo pipefail

if ! command -v go >/dev/null 2>&1; then
  echo "go 沒有安裝，略過 mutant 編譯檢查（CI 的 mutation job 仍會擋）" >&2
  exit 0
fi

to="${PRE_COMMIT_TO_REF:-HEAD}"
if [[ "$(git rev-parse "$to^{commit}")" != "$(git rev-parse HEAD)" ]]; then
  echo "要推的不是目前 checkout 的 commit，略過 mutant 編譯檢查（CI 的 mutation job 仍會擋）" >&2
  exit 0
fi

from="${PRE_COMMIT_FROM_REF:-}"
if [[ -z "$from" || "$from" =~ ^0+$ ]]; then
  from="$(git merge-base origin/dev "$to" 2>/dev/null || true)"
fi
if [[ -z "$from" ]]; then
  echo "找不到和 origin/dev 的共同起點，略過 mutant 編譯檢查（CI 的 mutation job 仍會擋）" >&2
  exit 0
fi

dirty="$(git diff --name-only HEAD -- 'mutation/*.json' '*.go')"
if [[ -n "$dirty" ]]; then
  printf '這些檔有還沒 commit 的改動，檢查的是工作樹的內容，不是要推的內容：\n%s\n' "$dirty" >&2
fi

exec python3 scripts/mutation/run.py --compile --changed-since "$from" "$@"
