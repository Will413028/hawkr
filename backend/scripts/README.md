# Hawkr 本機腳本

這個目錄放本機用的腳本：資料庫初始化、一次性維運工具，以及 CI gate 的檢查腳本。
本檔說明開發者手動會用到的幾支；其餘腳本（CI gate、smoke test、一次性工具）的用途與參數寫在各自檔頭的註解／docstring 裡。

## 快速開始

在 `backend/` 目錄下：

```bash
make infra-up            # 啟動 Postgres 等基礎設施
make migrate             # 套用單體的 migration
make dev-seed            # 重置測試資料
```

## 前置需求

### 1. Docker（OrbStack）

本地容器只跑在 OrbStack，由 `make infra-up` 以 `docker-compose-infra.yml` 啟動。

### 2. Atlas CLI

產生 migration（`make atlas-diff`）需要 [Atlas](https://atlasgo.io/)：

```bash
# macOS
brew install ariga/tap/atlas

# Linux
curl -sSf https://atlasgo.sh | sh
```

### 3. PostgreSQL Client（選用）

只有在 host 上直接跑 `init-databases.sh` 或 `psql` 時才需要。要進本機資料庫，用容器內的 psql 就不必裝：

```bash
docker exec -it hawkr-postgres psql -U dbadmin -d postgres
```

## 腳本說明

### `local-testdb.sh` - 本機整合測試資料庫

使用本機 PostgreSQL 執行單體整合測試，不需容器；支援 `start <data-dir>`、`stop <data-dir>` 與 `url`。

### `init-databases.sh` - 建立資料庫

建立所有服務需要的 PostgreSQL 資料庫。

**使用方式:**
```bash
./scripts/init-databases.sh [local|prod]     # 預設 local
```

**功能:**
- 檢查資料庫是否已存在（避免重複建立），對既有資料庫完全不寫入
- 依腳本內 `DATABASES` 陣列建立資料庫 —— **該陣列是資料庫清單的唯一真實來源**，新增服務時改那裡
- `local` 連 `localhost:5432`；`prod` 的 host 沒有預設值，必須以 `DB_HOST` 明確指定，且強制 `sslmode=require`
- 需要 `DB_PASSWORD` 環境變數；被 postgres 容器當 entrypoint 執行時會自動沿用 `POSTGRES_USER` / `POSTGRES_PASSWORD`

**範例:**
```bash
# 在 host 上對本機環境執行（需本機已安裝 psql）
DB_PASSWORD=<本機 postgres 密碼> ./scripts/init-databases.sh local
```

postgres 容器在資料目錄第一次建立時會自動執行它。

## Makefile 命令（資料庫相關）

在 `backend-payuni` 目錄下：

| 命令 | 說明 |
|------|------|
| `make db-init` | 建立所有資料庫（`make db-init-local` 為同一目標；內部呼叫 `./scripts/init-databases.sh local`） |
| `make atlas-validate-all` | 離線驗證所有單體模組與舊服務的 migration 目錄完整性（CI：backend-db-proto-checks）（`atlas.sum` 與檔案對得上），不需連 DB |

## 環境說明

### Local 環境

- **資料庫位置:** localhost:5432（`docker-compose-infra.yml` 的 `hawkr-postgres` 容器）
- **啟動方式:** `make infra-up`
- **帳號密碼:** 見 `docker-compose-infra.yml`

### Dev / Prod

遠端資料庫的 migration 一律由 CI/CD 的 migrate job 套用，禁止 SSH 手跑 DDL，也禁止從本機執行 `atlas migrate apply`。

## 目前支援的服務

以下 Go 服務使用 Atlas migration（有 `db/atlas.hcl` 配置）：

| 服務 | 資料庫 |
|------|--------|
| notification-service | hawkr_notification |

現況以 `ls internal/modules/*/db/atlas.hcl internal/platform/*/db/atlas.hcl` 為準。Java 服務不使用 Atlas，schema 由各服務的 Flyway 在啟動時套用。

## 常見問題

### Q: 服務起不來，說 database does not exist？

**A:** 多半是這台機器的 postgres volume 建立得比該服務早，init script 不會再跑一次。
執行 `make db-init-local` 補建，再 `make migrate` 套用 schema。

### Q: `make migrate` 或 `make dev-seed` 失敗？

**A:** 依序檢查：

1. **postgres 容器是否在跑？** `docker ps | grep hawkr-postgres`
2. **migration 目錄是否完整？** 在 `backend/` 跑 `make atlas-validate-all`

## 新增 Migration

表、約束與索引改 `internal/modules/<模組>/db/schema.sql` 後跑 `make atlas-diff module=<模組> name=<名稱>`，規則見 `backend/AGENTS.md`。

## 本地資料整組清掉

```bash
docker compose -f docker-compose-infra.yml down -v
make infra-up
make migrate
make dev-seed
```
