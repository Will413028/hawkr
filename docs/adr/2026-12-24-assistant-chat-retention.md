# AI 助理對話：最後活動後 90 天刪除，買家刪除時立即清掉原文

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-24） |
| 領域 | ai-agent |
| 日期 | 2026-12-24 |
| 影響範圍 | `backend/internal/modules/assistant`、`backend/internal/modules/procurement`、`backend/internal/platform/llm`、website 隱私權頁 |

## 脈絡

助理有兩套資料。訂單助理（`assistant`）沒有對外的刪除方法，也沒有訂閱刪帳號事件，對話永久保留。採購助理（`procurement`）在刪帳號時會清除，但買家刪除對話只標成已刪除，原文仍在資料庫。`2026-12-24-order-purge-covers-aftersales-content-and-assistant-chats.md` 寫「助理對話目前沒有任何刪除路徑」，只對訂單助理成立。

約束：
- 清除無法復原（inherited，仍成立）。
- 採購對話是買家看報價與接受報價的入口，標成刪除後買賣雙方都不能再回應（inherited：`backend/docs/modules/procurement.md`）。
- Gemini API 的防濫用紀錄保存 55 天，免費版會拿內容改進產品（external：Google 文件）；DeepSeek API 的保存天數查不到（external）。

## 選項

- 保存期：最後活動後 90 天整段刪除（Shopify Sidekick 約 3 個月、AWS 主控台助理 90 天）；再加上刪除對話內過期的舊訊息（要成對切開工具呼叫）；30 天（大宗採購常隔數週才回來）；留到使用者刪除（通用聊天產品的做法）。
- 進行中或已成交的採購對話：延後；只延後進行中的；沒有例外。
- 已送給賣家的規格與備註：保留；沒成交的清空；全部清空。
- DeepSeek：正式環境禁用；保留；改用零保存的 Vertex AI。

## 決策

1. 兩套助理的對話都在最後一次活動滿 90 天後整段刪除。
2. 採購對話自動到期有三個例外，任一成立就延後：詢價未過回覆期限、有仍有效的報價、有接受單的訂單個資尚未清除。買家主動刪除與刪除帳號不受例外限制。
3. 買家刪除對話時，原文、助理回覆、標題、預覽與執行紀錄在同一個 transaction 清掉。已發布的需求保留清空文字的對話列，因為賣家寫入靠它判斷需求已關閉；未發布的需求整筆刪除。
4. 刪除帳號時兩套助理的對話一起刪除。
5. 已發布需求的規格與給賣家的備註保留為交易紀錄，隱私權頁寫明。
6. 訂單助理不先做刪除對話的 API；任何 client 上線它的畫面時，刪除功能在同一步交付。
7. 正式環境只用付費版 Gemini；設定 DeepSeek 模型時啟動失敗，開發與評測仍可用。

## 理由

有明確用途的助理採短期限，90 天涵蓋一次採購的來回。隱藏不等於刪除，買家按了刪除就要真的清掉。供應商的保存天數查不到，就無法對使用者承諾刪除時間。

## 預期結果

- 一直使用的對話，舊訊息會一直保留。
- 買家誤填在規格或備註的個資會留在已送出的需求裡。
- 少一個備援的模型供應商。
- 刪除後 Gemini 端最多再留 55 天，隱私權頁照實寫。

## 後續

- 實作在計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 11h。
- 上線前確認 Gemini 金鑰所屬專案已開啟付費。

## 撤銷條件

- 量到買家常在 90 天後回到舊對話，或有法規要求更短：重新決定期限。
- 需要對使用者承諾供應商端零保存：改評估 Vertex AI。

## 相關

- Shopify Sidekick：https://help.shopify.com/en/manual/ai-powered-tools/sidekick/memory
- AWS 主控台助理：https://docs.aws.amazon.com/assistant/latest/userguide/using-assistant.html
- ChatGPT 刪除後 30 天內清除：https://help.openai.com/en/articles/8983778-chat-and-file-retention-policies-in-chatgpt
