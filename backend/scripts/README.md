# Hawkr 本機腳本

這個目錄放本機用的腳本與 CI gate 的檢查腳本。
本檔說明開發者手動會用到的幾支；其餘腳本的用途與參數見各自的檔案與呼叫它的 workflow 或 Makefile。

## 快速開始

在 `backend/` 目錄下：

```bash
make infra-up            # 啟動物件儲存與 OTel collector
make db-create           # 建立資料庫 hawkr（已存在就略過）
make migrate             # 套用單體的 migration
make dev-seed            # 重置測試資料
```

## 前置需求

### 1. PostgreSQL 19

本機資料庫用直接裝在機器上的 PostgreSQL，各專案共用同一個 server、各用自己的 database：

```bash
brew install postgresql@19
brew services start postgresql@19
export PATH="$(brew --prefix postgresql@19)/bin:$PATH"
```

連線用作業系統的使用者，不設密碼。`make db-create` 以 `C.UTF-8` 建立 `hawkr`，排序依碼位，與 CI 的 Alpine 映像相同。進資料庫：`psql -h localhost hawkr`。

### 2. Docker（OrbStack）

物件儲存與 OTel collector 由 `make infra-up` 以 `docker-compose-infra.yml` 啟動；程式碼生成與整合測試用一次性的容器。

### 3. Atlas CLI

產生 migration（`scripts/rebaseline.sh`、`make atlas-diff`）需要 [Atlas](https://atlasgo.io/)：

```bash
# macOS
brew install ariga/tap/atlas

# Linux
curl -sSf https://atlasgo.sh | sh
```

## 腳本說明

### `local-testdb.sh` - 本機整合測試資料庫

使用本機 PostgreSQL 執行單體整合測試，不需容器；支援 `start <data-dir>`、`stop <data-dir>` 與 `url`。

## Makefile 命令（資料庫相關）

在 `backend/` 目錄下：

| 命令 | 說明 |
|------|------|
| `make atlas-validate-all` | 離線驗證所有 migration 目錄完整性（`atlas.sum` 與檔案對得上，CI：backend db checks），不需連 DB |

## 環境說明

### Local 環境

- **資料庫位置:** localhost:5432 的 `hawkr`（本機的 PostgreSQL 19）
- **啟動方式:** `brew services start postgresql@19`

### Dev / Prod

遠端資料庫的 migration 一律由 CI/CD 的 migrate job 套用，禁止 SSH 手跑 DDL，也禁止從本機執行 `atlas migrate apply`。

## 常見問題

### Q: 服務起不來，說 database does not exist？

**A:** 跑 `make db-create`，再跑 `make migrate`。

### Q: `make migrate` 或 `make dev-seed` 失敗？

**A:** 依序檢查：

1. **PostgreSQL 是否在跑？** `pg_isready -h localhost`
2. **migration 目錄是否完整？** 在 `backend/` 跑 `make atlas-validate-all`

## Migration

第一次部署之前，改 `schema.sql` 或 `objects.sql` 後跑 `scripts/rebaseline.sh <模組或平台套件>` 重產 baseline，本機資料庫照下一節清掉重建。第一次部署之後改跑 `make atlas-diff module=<模組> name=<名稱>` 追加。規則見 `backend/AGENTS.md`。

## 本地資料整組清掉

```bash
dropdb -h localhost --if-exists hawkr
docker compose -f docker-compose-infra.yml down -v --remove-orphans
make infra-up
make db-create
make migrate
make dev-seed
```
