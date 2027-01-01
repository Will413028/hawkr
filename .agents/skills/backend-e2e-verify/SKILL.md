---
name: backend-e2e-verify
description: Proves a backend change end-to-end on the local stack (monolith, local Postgres) with a dev token instead of a real login, reading results back from the DB. Use when a backend change needs live evidence beyond unit and integration tests, or when designing the scenario list for a characterization test.
---

# backend-e2e-verify

單元與 integration 測試證明程式碼的意圖；這份 skill 證明組裝起來的系統真的這樣做：請求經過單體的認證、寫進 DB 的是哪個身分。只在本機跑，不連任何外部環境（`backend/AGENTS.md`
單體規則 7：不得出現舊公司的端點）。

這份 skill 是探索與設計特性測試情境的工具，不是任何步驟的驗收：特性測試以 CI `backend-monolith.yml` integration job 的結論為證據。

## 1. 起環境

依 `backend/AGENTS.md`「指令」（本機的 docker context、port 衝突等差異看 `AGENTS.local.md`）：

```bash
cd backend
make infra-up            # Garage、OTel collector
make db-create           # 在本機 PostgreSQL 建立 hawkr
make migrate             # 單體的 schema
make serve               # 入口 :8080；Connect 在根路徑（/hawkr.<package>.<Service>/…）
make worker              # River job；驗非同步結果時必須起，只起 serve 驗不到
```

`curl -fsS localhost:8080/readyz` 回 204 才開始。

## 2. 取得身分

```bash
TOKEN=$(make -s dev-token args='-account 019a0000-0000-7000-8000-000000002001')   # seed 的買家（為既有帳號建 App 種類的 session）
make -s dev-token args='-account 019a0000-0000-7000-8000-000000000009'               # seed 的賣家
make -s dev-token args='-admin -user dev_ops'              # 後台
```

- seed 帳號在 `infra/seed-data/01-account.sql`，帳號 ID、`buyer_id`、`store_id` 都是固定的 uuid；買家對到哪個帳號看檔內的 `seed_buyers`。
- 需要全新帳號時不帶 `-account`（`make -s dev-token`）：建立一個沒有登入身分的新帳號，ID 印到 stderr，不會動到其他測試資料。帳號 ID 不存在是錯誤，不會默默建立。
- 驗證產生的資料用可辨識的前綴（店名、備註），驗完清掉；不要沿用前一輪留下的帳號或資料 ID。
- token 是本機金鑰簽的，不要貼進 commit、issue 或 log。

## 3. 驅動與讀回

```bash
curl -sS -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -X POST localhost:8080/hawkr.<package>.<Service>/<Method> -d '{...}'
```

Connect 的路徑與欄位以根目錄 `api/` 的 proto 為準。

- **寫入回 200 不證明寫對了身分**：讀回來（GET 一次，或直接查 DB 的業務鍵欄位）才算。寫在錯的身分底下，從呼叫端看與成功一模一樣。
- 查 DB：`psql -h localhost hawkr -c '<SQL>'`。表寫完整名稱（`identity.accounts`、`buyer.buyers`）。
- 業務表用業務鍵（`buyer_id`、`store_id`），`account_id` 只是登入 principal。斷言讀回的值落在哪個 ID 空間。

## 4. 情境矩陣

每個斷言都要有這一輪的實際回應作證據（HTTP 狀態、錯誤原因、必要時 DB 讀回），不沿用以前的結果。最少覆蓋：

- happy path，用 seed 或當場建立的資料；
- 改動新增或修改的每個分支與錯誤原因，各自的觸發條件；
- 權限邊界：跨帳號存取（IDOR）、缺角色或 capability、管理員與一般帳號；
- 冪等與重放：同一個冪等鍵重送、重複確認、first-accept-wins；
- 非同步側：worker 跑完後的 DB 狀態與 ID 空間（`account_id`／`buyer_id`／`store_id`）；

沒跑的情境寫「未跑（原因）」，不留空白。

## 5. 從手動到測試

同一組情境需要第二次手動重跑時，改寫成特性測試，讓 CI 重用：`make new-characterization name=<模組>`
產生骨架（integration 測試，見 `backend/AGENTS.md`）。手動驗證只留給還沒有測試骨架的情況。
