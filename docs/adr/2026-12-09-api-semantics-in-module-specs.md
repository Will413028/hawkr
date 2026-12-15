# 對外 API 的行為寫在模組規格，proto 不寫說明

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-09） |
| 領域 | contract |
| 日期 | 2026-12-09 |
| 影響範圍 | `api/`（proto）、`docs/conventions/api-design-guidelines-connect.md`、`backend/docs/modules/`、根目錄 `AGENTS.md` 的註解規則 |

## 脈絡

API 規範以 proto 註解取代舊的 Swagger 文件，同時 `backend/docs/modules/` 的模組規格與 ADR 也描述同一批對外行為，兩份要一起改（例：`PublicStore.update_time` 的語意改變時，proto 註解、`backend/docs/modules/seller/lifecycle.md` 與沿用盤點三處同步）。2026-12-09 量測：`api/hawkr` 有約 3855 行註解，buf lint 的 COMMENTS 規則會報 2726 處沒寫。

約束：
- 外部：對外 API 的使用方只有同一個 repo 的 website 與 admin，沒有第三方或獨立團隊（根目錄 `AGENTS.md` 地圖；ADR `docs/adr/2026-12-06-ios-only-swift-single-app.md`：Flutter App 已移除）。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：每個 proto 元素都寫說明（Google AIP-192），以 buf COMMENTS 規則守門 | 補 2726 處，其中多數重複名稱與型別；與模組規格兩份並存、會漂移 | 否決：它服務看不到伺服器的使用方，本 repo 沒有 |
| 只寫名稱、型別與 `field_behavior` 說不清楚的行為 | 仍是兩份 | 否決：同上的漂移 |
| proto 不寫說明，行為寫在模組規格，理由寫在 ADR | client 與 AI 要讀模組規格才知道語意 | 採用 |

## 決策

`api/` 的 proto 不寫說明註解。對外行為（語意、單位、空值、預設與上限、伺服器負責的規則）寫在 `backend/docs/modules/` 的模組規格，理由寫在 ADR。

## 後果

- 現有 proto 註解移除前，先確認裡面的語意都已在模組規格；這件事另排一步，在 B4-6b1 與 PR #607 合併之後做，之前不新增 proto 註解。
- 移除完成後，`scripts/check-no-comments.py` 加入 `.proto`，由 repo-hygiene 守住。
- 推翻條件：API 開放給第三方、App 交給獨立團隊，或 client 移到另一個 repo。
