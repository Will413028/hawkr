#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
image="${1:?sqlc image required}"
stage="$(mktemp -d "$root/.sqlc-stage.XXXXXX")"
trap 'rm -rf "$stage"' EXIT
for db in "$root"/internal/modules/*/db "$root"/internal/platform/preservation/db; do
  [ -d "$db" ] || continue
  module="$(basename "$(dirname "$db")")"
  mkdir -p "$stage/$module"
  cp -R "$db" "$stage/$module/db"
done
mkdir -p "$stage/platform/contentmatch/db"
cp "$root/internal/platform/contentmatch/db/pub.sql" "$stage/platform/contentmatch/db/pub.sql"
for db in "$stage"/*/db; do
  [ -f "$db/sqlc.yaml" ] || continue
  compgen -G "$db/queries/*.sql" >/dev/null || continue
  module="$(basename "$(dirname "$db")")"
  docker run --rm -u "$(id -u):$(id -g)" -v "$stage:/work" -w "/work/$module/db" "$image" generate
done
for generated in "$stage"/*/internal/store; do
  [ -d "$generated" ] || continue
  module="$(basename "$(dirname "$(dirname "$generated")")")"
  if [ -d "$root/internal/modules/$module" ]; then
    target="$root/internal/modules/$module/internal/store"
  else
    target="$root/internal/platform/$module/internal/store"
  fi
  rm -rf "$target"
  cp -R "$generated" "$target"
done
