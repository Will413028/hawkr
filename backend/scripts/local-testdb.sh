#!/usr/bin/env bash
set -euo pipefail

fail() {
  printf '錯誤：%s\n' "$1" >&2
  exit 1
}

port="${HAWKR_TESTDB_PORT:-55432}"
pg_bin="${PG_BIN:-}"

pg_tool() {
  local name="$1"
  if [[ -n "$pg_bin" ]]; then
    printf '%s/%s' "${pg_bin%/}" "$name"
  else
    command -v "$name" || return 1
  fi
}

for tool in pg_ctl initdb pg_isready; do
  tool_path="$(pg_tool "${tool}")" || fail "找不到 ${tool}，請安裝 PostgreSQL 或設定 PG_BIN。"
  [[ -x "${tool_path}" ]] || fail "找不到可執行的 ${tool}：${tool_path}"
done

pg_ctl_path="$(pg_tool pg_ctl)"
initdb_path="$(pg_tool initdb)"
pg_isready_path="$(pg_tool pg_isready)"
version="$($pg_ctl_path --version)"
[[ "$version" =~ \(PostgreSQL\)[[:space:]]+([0-9]+)\.([0-9]+) ]] || fail "無法辨識 PostgreSQL 版本：$version"
[[ "${BASH_REMATCH[1]}" == 18 ]] || fail "PostgreSQL 主版本需為 18；目前是 ${BASH_REMATCH[1]}。"

case "${1:-}" in
  url)
    [[ $# -eq 1 ]] || fail "用法：$0 url"
    printf 'HAWKR_TESTDB_URL=postgres://postgres@127.0.0.1:%s/postgres?sslmode=disable\n' "$port"
    ;;
  start)
    [[ $# -eq 2 ]] || fail "用法：$0 start <data-dir>"
    data_dir="$2"
    mkdir -p "$data_dir"
    if [[ ! -f "$data_dir/PG_VERSION" ]]; then
      "$initdb_path" -D "$data_dir" -U postgres --auth=trust -E UTF8
    fi
    ncpu="$(getconf _NPROCESSORS_ONLN)"
    max_connections=$((ncpu * ncpu * 13 + 50))
    (( max_connections >= 100 )) || max_connections=100
    "$pg_ctl_path" -D "$data_dir" -l "$data_dir/server.log" -o "-p $port -c unix_socket_directories='' -c listen_addresses=127.0.0.1 -c max_connections=$max_connections" start -w
    "$pg_isready_path" -h 127.0.0.1 -p "${port}" >/dev/null || fail "PostgreSQL 未就緒（127.0.0.1:${port}）。"
    printf 'HAWKR_TESTDB_URL=postgres://postgres@127.0.0.1:%s/postgres?sslmode=disable\n' "$port"
    ;;
  stop)
    [[ $# -eq 2 ]] || fail "用法：$0 stop <data-dir>"
    data_dir="$2"
    "$pg_ctl_path" -D "$data_dir" stop -m fast
    if [[ -f "$data_dir/PG_VERSION" ]]; then
      rm -rf -- "$data_dir"
    fi
    ;;
  *)
    fail "用法：$0 {start <data-dir>|stop <data-dir>|url}"
    ;;
esac
