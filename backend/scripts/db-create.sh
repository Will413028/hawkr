#!/usr/bin/env bash
set -euo pipefail

url="${1:?用法：scripts/db-create.sh <DATABASE_URL>}"
base="${url%%\?*}"
query="${url#"$base"}"
name="${base##*/}"
admin="${base%/*}/postgres${query}"

[ -n "$name" ] || { echo "error: DATABASE_URL 沒有資料庫名稱" >&2; exit 1; }

exists="$(echo "SELECT count(*) FROM pg_database WHERE datname = :'name'" | psql -X -v ON_ERROR_STOP=1 -v name="$name" -tA "$admin")"
if [ "$exists" = 1 ]; then
	echo "資料庫 $name 已存在"
	exit 0
fi
createdb --maintenance-db="$admin" -T template0 -E UTF8 --locale=C --locale-provider=builtin --builtin-locale=C.UTF-8 "$name"
echo "已建立資料庫 $name"
