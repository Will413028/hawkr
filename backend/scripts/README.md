# Hawkr 本機腳本

這個目錄放本機用的腳本與 CI gate 的檢查腳本。
本檔說明開發者手動會用到的幾支；其餘腳本的用途與參數見各自的檔案與呼叫它的 workflow 或 Makefile。

## 快速開始

在 `backend/` 目錄下：

```bash
make infra-up            # 啟動 Postgres 等基礎設施
make migrate             # 套用單體的 migration
make dev-seed            # 重置測試資料
```

## 前置需求

### 1. Docker（OrbStack）

本地容器只跑在 OrbStack，由 `make infra-up` 以 `docker-compose-infra.yml` 啟動。資料庫 `hawkr` 在資料目錄第一次建立時由 compose 的 `POSTGRES_DB` 建立。

### 2. Atlas CLI

產生 migration（`scripts/rebaseline.sh`、`make atlas-diff`）需要 [Atlas](https://atlasgo.io/)：

```bash
# macOS
brew install ariga/tap/atlas

# Linux
curl -sSf https://atlasgo.sh | sh
```

### 3. PostgreSQL Client（選用）

要進本機資料庫，用容器內的 psql 就不必裝：

```bash
docker exec -it hawkr-postgres psql -U dbadmin -d hawkr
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

- **資料庫位置:** localhost:5432（`docker-compose-infra.yml` 的 `hawkr-postgres` 容器）
- **啟動方式:** `make infra-up`
- **帳號密碼:** 見 `docker-compose-infra.yml`

### Dev / Prod

遠端資料庫的 migration 一律由 CI/CD 的 migrate job 套用，禁止 SSH 手跑 DDL，也禁止從本機執行 `atlas migrate apply`。

## 常見問題

### Q: 服務起不來，說 database does not exist？

**A:** 這台機器的 postgres volume 建立得比 `POSTGRES_DB` 的設定早。照下面「本地資料整組清掉」重建。

### Q: `make migrate` 或 `make dev-seed` 失敗？

**A:** 依序檢查：

1. **postgres 容器是否在跑？** `docker ps | grep hawkr-postgres`
2. **migration 目錄是否完整？** 在 `backend/` 跑 `make atlas-validate-all`

## Migration

第一次部署之前，改 `schema.sql` 或 `objects.sql` 後跑 `scripts/rebaseline.sh <模組或平台套件>` 重產 baseline，本機資料庫照下一節清掉重建。第一次部署之後改跑 `make atlas-diff module=<模組> name=<名稱>` 追加。規則見 `backend/AGENTS.md`。

## 本地資料整組清掉

```bash
docker compose -f docker-compose-infra.yml down -v
make infra-up
make migrate
make dev-seed
```
