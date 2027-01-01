#!/usr/bin/env bash
set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m'

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
SEED_DIR="${SCRIPT_DIR}/seed-data"
BACKEND_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

echo -e "${BLUE}========================================${NC}"
echo -e "${BLUE}Hawkr 測試資料初始化${NC}"
echo -e "${BLUE}========================================${NC}"
echo ""

DATABASE_URL="${MONOLITH_DATABASE_URL:-postgres://localhost:5432/hawkr?sslmode=disable}"

if ! psql -X "$DATABASE_URL" -tAc 'SELECT 1' >/dev/null; then
  echo -e "${RED}錯誤: 連不上資料庫${NC}"
  echo "請確認本機 PostgreSQL 在跑，並在 backend 跑過 make db-create"
  exit 1
fi

if [ "$(psql -X "$DATABASE_URL" -tAc "SELECT to_regclass('identity.accounts') IS NOT NULL AND to_regclass('buyer.buyers') IS NOT NULL AND to_regclass('seller.stores') IS NOT NULL")" != "t" ]; then
  echo -e "${RED}錯誤: 單體的 identity、buyer 或 seller schema 不存在${NC}"
  echo "請先在 backend 跑 make migrate"
  exit 1
fi

declare -a SEEDS=(
  "01-account.sql:帳號與買家"
  "@dev-seed-stores:賣家（seller 模組）"
)


echo -n -e "${BLUE}[前提檢查]${NC} make dev-seed-check..."
if output=$(make -C "$BACKEND_DIR" dev-seed-check "DATABASE_URL=$DATABASE_URL" 2>&1); then
  echo -e " ${GREEN}成功${NC}"
else
  echo -e " ${RED}失敗，未寫入任何資料${NC}"
  echo "$output" | tail -30
  exit 1
fi

SUCCESS=0
FAILED=0

for entry in "${SEEDS[@]}"; do
  IFS=':' read -r file label <<< "$entry"
  filepath="${SEED_DIR}/${file}"

  if [[ "$file" == @* ]]; then
    target="${file#@}"
    echo -n -e "${BLUE}[${label}]${NC} make ${target}..."
    if output=$(make -C "$BACKEND_DIR" "$target" "DATABASE_URL=$DATABASE_URL" 2>&1); then
      echo -e " ${GREEN}成功${NC}"
      ((SUCCESS+=1))
    else
      echo -e " ${RED}失敗${NC}"
      echo -e "${RED}  錯誤詳情:${NC}"
      echo "$output" | tail -20
      ((FAILED+=1))
    fi
    continue
  fi

  if [ ! -f "$filepath" ]; then
    echo -e "${RED}[${label}] 跳過 - 找不到 ${file}${NC}"
    ((FAILED+=1))
    continue
  fi

  echo -n -e "${BLUE}[${label}]${NC} 匯入..."

  if output=$(psql -X "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$filepath" 2>&1); then
    echo -e " ${GREEN}成功${NC}"
    ((SUCCESS+=1))
  else
    echo -e " ${RED}失敗${NC}"
    echo -e "${RED}  錯誤詳情:${NC}"
    echo "$output" | tail -20
    ((FAILED+=1))
  fi
done

echo ""
echo -e "${BLUE}========================================${NC}"
echo -e "成功: ${GREEN}${SUCCESS}${NC} / 失敗: ${RED}${FAILED}${NC}"
echo -e "${BLUE}========================================${NC}"

if [ ${FAILED} -gt 0 ]; then
  exit 1
fi

echo ""
echo -e "${GREEN}測試資料初始化完成!${NC}"
echo ""
echo "測試帳號:"
echo "  賣家帳號 019a0000-0000-7000-8000-000000000009 → 店家 019a0000-0000-7000-8000-000000001009 (翠綠有機農場)"
echo "  賣家帳號 019a0000-0000-7000-8000-000000000004 → 店家 019a0000-0000-7000-8000-000000001004 (澎湖鮮味水產)"
echo "  買家 019a0000-0000-7000-8000-000000002001 (王小明)"
echo "  買家 019a0000-0000-7000-8000-000000002002 (林美玲)"
echo "  買家 019a0000-0000-7000-8000-000000003001 (陳大偉，還沒開店)"
