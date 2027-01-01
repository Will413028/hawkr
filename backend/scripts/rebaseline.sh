#!/bin/bash
set -euo pipefail

name="${1:?用法：scripts/rebaseline.sh <模組或平台套件>}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
dir=""
for candidate in "$root/internal/modules/$name/db" "$root/internal/platform/$name/db"; do
	if [ -f "$candidate/atlas.hcl" ]; then dir="$candidate"; fi
done
[ -n "$dir" ] || { echo "error: $name 沒有 db/atlas.hcl" >&2; exit 1; }

baseline=20261231000000_baseline.sql
seeds=20261231000001_seeds.sql

sources=("$dir/schema.sql")
if [ -f "$dir/objects.sql" ]; then sources+=("$dir/objects.sql"); fi

mkdir -p "$dir/migrations"
for file in "$dir/migrations"/*.sql; do
	if [ -e "$file" ] && [ "$(basename "$file")" != "$seeds" ]; then rm "$file"; fi
done
cat "${sources[@]}" >"$dir/migrations/$baseline"

cd "$dir"
atlas migrate hash --dir file://migrations
