# DB Migration 相容性規範（expand–contract）

> 第一次部署前本規範不是約束（根目錄 `AGENTS.md`「上線前不受相容性約束」）；上線後生效。migration 檔案本身的規則見〈單體開發規範〉§2 規則 6。

## 一、為什麼需要

部署期間新 schema 會先於舊版程式停止服務而生效（`hawkr migrate` 在新版上線前套用），而且 migration 只有往前、沒有 down。每個 migration 都必須讓舊版程式在新 schema 上仍能正常運作；部署失敗時回滾程式不會回滾 schema，含 schema 變更的 release 要寫明 roll-forward 步驟。

## 二、安全變更（單一 release 可直接做）

- 加表。
- 加欄位：必須 `NULL` 或帶 `DEFAULT`。
- 加 index：用 `CREATE INDEX CONCURRENTLY`。
- 加或放寬 constraint：僅當既有資料全數滿足，且舊版程式的寫入不會違反。
- 加碼值（欄位是 `text` 加 `CHECK`，放寬 `CHECK` 即可）。

## 三、新增衍生欄位必須回填既有列

`ADD COLUMN ... DEFAULT` 把每一列填成同一個值，不保證語意正確。新欄位的值能由同表既有欄位推導時（狀態欄對應 `deleted_at`、`cancelled_at` 這類時間戳，可由既有欄位判定的布林旗標，正規化或反正規化的欄位）：

1. `ADD COLUMN ... DEFAULT <新列的預設值>`。
2. 同一個 migration 檔內緊接回填。`schema.sql` 表達不了資料回填，`atlas migrate diff` 之後把 `UPDATE` 追加到剛生成、尚未套用的那一檔，再跑 `atlas migrate hash`。
3. 不變式恆真時一併加 `CHECK`。

回填不可拆到下一個 release。

## 四、危險變更（拆成三個 release）

改欄位名、刪欄位、改型別、改成 `NOT NULL`、收緊 constraint、刪表、下架既有碼值，會讓舊版程式壞掉，不得在單一 release 完成。以欄位改名為例：

| 階段 | DB 變更 | 程式變更 |
|---|---|---|
| Expand（R1） | 加新欄位（nullable）並回填 | 雙寫；讀新欄位、退回舊欄位 |
| 停用（R2） | 無 | 完全停止讀寫舊欄位 |
| Contract（R3） | 移除舊欄位 | 無 |

- 三次獨立部署，每次確認前一版已完全退場才進下一段。
- 「停用」以生成後的 SQL 判定：sqlc 會把 `SELECT *`、`RETURNING *` 展開成具名欄位清單，R2 要改成顯式欄位清單。驗收是把上一版生成的每一支 SQL 以 `PREPARE` 打到已套用本版 migration 的資料庫，全部通過。
- 表是空的不能當作跳過的理由：欄位或表不存在在 parse／plan 期就報錯。

## 五、相關文件

- [PostgreSQL 設計規範與最佳實踐](postgresql-design-guidelines-and-best-practices.md)
