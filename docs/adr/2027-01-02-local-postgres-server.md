# 開發用本機的 PostgreSQL 19，版本與正式環境、CI 相同

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2027-01-02） |
| 領域 | architecture |
| 日期 | 2027-01-02 |
| 影響範圍 | `backend/docker-compose-infra.yml`、`backend/Makefile`、`backend/scripts/{atlas-diff,local-testdb}.sh`、`backend/internal/platform/testdb`、第一次部署的資料庫版本 |

## 背景

- 開發機上同時有多個專案要用 PostgreSQL。hawkr 的 compose 另外開一個容器，和本機的伺服器搶 `localhost:5432`，連線會接到錯的那一個。
- 系統從未上線，換主版本沒有資料要搬。

## 決定

- 全部用 PostgreSQL 19：本機開發、CI 的 integration、產生 migration 的暫時容器，以及第一次部署。
- 本機開發連同一台 PostgreSQL 伺服器，每個專案一個資料庫；hawkr 的由 `make db-create` 建立，`docker-compose-infra.yml` 不含資料庫。
- 資料庫的排序固定為 builtin provider 的 `C.UTF-8`，不跟著作業系統的 locale，和 CI 容器的排序相同。

## 沒有採用

| 選項 | 為什麼 |
|---|---|
| compose 裡放釘住版本的容器 | 版本不必靠每台機器自己裝，是它的好處；代價是每個專案一份常駐容器與一個埠。目前只有一位開發者，版本由 README 與 CI 守 |
| 停在 18 | 之後仍要升；上線前升級不用搬資料 |

## 代價

- 伺服器升級或重啟時，這台機器上的所有專案一起受影響，連線上限也共用。
- 新機器要先自己安裝 PostgreSQL 19。

## 應該重新評估的條件

- 有第二位開發者，或本機與 CI 的版本不一致造成過一次錯誤：改回釘住版本的容器。
