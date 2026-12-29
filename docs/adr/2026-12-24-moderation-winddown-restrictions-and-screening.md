# 審查合成一個決定模組；關店先停止接單再走完；限制與保留每個來源一列；重複違規內容分級處理

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-24）；細化 `2026-12-23-module-boundaries-by-writer-and-transaction.md` 的「頂層信任與安全模組」與「流程模組」。各搬遷步驟完成時，另以整併的 ADR 取代 `2026-12-06-seller-governance-consolidated.md`、`2026-10-29-account-suspension-and-moderation.md`、`2026-12-14-content-match-repost-detection.md` 的對應段落；`2026-09-30-account-deletion-module.md` 已由 `2026-12-24-offboarding-process-manager-consolidated.md` 取代；買家限制存放由 `2026-12-28-moderation-owns-review-and-enforcement-consolidated.md` 取代；重複違規內容的處理由 `2026-12-29-hold-high-confidence-reposts-at-save.md` 取代；登記保留與清除的互斥由 `2026-12-30-hold-registry-lock.md` 取代 |
| 領域 | architecture |
| 日期 | 2026-12-24 |
| 影響範圍 | `seller`、`moderation`、`accountsuspension`、`accountdeletion`、`identity`、`buyer`、`catalog`、`social`、`review`、`im`、`ordering`、`backend/internal/platform/{contentmatch,preservation}`、`api/`、website、admin |

## 脈絡

- 治理案件有兩套，分在 `seller` 與 `moderation`；檢舉有兩個入口。
- 有未完成訂單時，店主關店被拒、終止合作每小時重試、刪帳號另有等待狀態，三套規則。查詢都在交易外，結帳不鎖店家，關閉前一刻成立的訂單會變成孤兒（讀程式推得）。
- 店家限制從處分紀錄即時推算；依法保留有兩套來源。
- 重複上架的違規內容一律先公開，再由背景比對。

約束：external：系統未上線，沒有資料與相容性約束。inherited，不再成立：「和現有程式一致」。

## 選項與決策

| 題目 | 採用 | 業界 | 沒有採用 |
|---|---|---|---|
| 審查 | 擴大 `moderation` 成為唯一的決定者，狀態留在被影響的模組 | Ozone 用同一種狀態管帳號、貼文與聊天，再呼叫資料主機執行（<https://raw.githubusercontent.com/bluesky-social/atproto/main/lexicons/tools/ozone/moderation/defs.json>） | 新名稱 `trustsafety`：多一個名字，沒有多一個能力 |
| 關店 | `seller` 新增「關閉中」，立刻停止接單，訂單與售後了結才關閉 | Etsy 可帶著未完成訂單關店並繼續處理；eBay 等交易走完（<https://help.etsy.com/hc/en-us/articles/115015777088-How-to-Close-Your-Etsy-Shop>、<https://www.ebay.com/help/account/changing-account-settings/closing-account?id=4199>） | 有未完成訂單就拒絕，只在交易內重查：賣家要自己反覆重試，三套規則仍在 |
| 限制與保留 | 每個來源一列，各自解除 | Google Vault 的保留重疊時各自有效（<https://support.google.com/vault/answer/7664657>） | 單一狀態欄：撤銷其中一個處分就會誤解除 |
| 重複違規內容 | 高信心在發布當下擋下，低信心發布後送人工 | YouTube 對複本會嘗試直接阻止上傳，其他交人判斷（<https://support.google.com/youtube/answer/10298392>） | 全部事後處理：已判定違規的複本會短暫公開 |
| 對外 API | 依使用者與對外概念分 package | AIP-121：API 不該照資料庫結構設計（<https://google.aip.dev/121>）；套用到模組邊界是推論 | package 跟著模組搬：模組每次重切都改契約 |

規則：

- `moderation` 保存檢舉、案件、認定、處分、申覆、主管機關來函與待審比對，在同一個交易裡往下呼叫擁有者。`accountsuspension` 刪除：帳號停權留在 `identity`；「有店家就不能停權」改成買家限制與帳號停權兩種範圍。
- 「關閉中」取代 `PENDING_DELETION`，每個來源記一列原因：種類（店主、終止、刪帳號）加來源識別碼，終止用處分的識別碼，所以兩個終止各自一列。店主只能取消自己的；終止被撤銷時由 `moderation` 解除該來源的原因。沒有剩餘原因就回到營業並發事件通知店家；進入時已結束的代行不恢復。關閉時把當時所有原因留在關店紀錄，之後全部撤銷才能重開。結帳以共享鎖鎖店家並重查可接單。
- `accountdeletion` 擴大並改名為 `offboarding`，由店家的狀態推進，不由 `moderation` 呼叫；兩個上層模組互不依賴。了結的條件：未完成的訂單、未結案的售後與售後期限。
- 不另設關閉期限：每一種未完成的訂單狀態都已有逾期自動推進的工作（付款逾時、逾期未出貨、自動完成、售後逾期）。
- 款項不擋關閉（Will 2026-12-24）：退款與撥款沒有保證會結束的期限，例如賣家的收款帳戶已停用；它們屬於 `payment`，關店後繼續處理。改由「清除收款帳戶」檢查還有沒有未了結的款項，有就不清除：先檢查款項再標記清除，等待期間仍可同步與開通，款項了結後自動重排；後台的重試與刪除對應套用同一個檢查。關閉中與關閉後，只要還有未了結的撥款，賣家仍可開通收款與查看收入。無法再開通的（例如帳號已刪除）列進後台卡住清單，由管理員登記已用其他方式撥付；沒有這個動作，錢就沒有出口。Etsy 關店後餘額也照撥款排程入帳（同上連結）。
- 終止時由管理員決定要不要取消未出貨的訂單並退款；選擇先存在處分上（終止可以預告、之後才生效），生效時帶進關閉原因，由 `offboarding` 執行。預設取消的終止理由：`FRAUD`、`FOOD_SAFETY_INCIDENT`、`PLATFORM_SECURITY`、`LICENSE_REVOKED`（Will 2026-12-24）；`LINKED_ACCOUNT` 跟隨它所關聯的處分；其餘由賣家出貨，逾期未出貨會自動取消。
- 店家與帳號的限制存在 `seller` 的一張表，只由 `seller` 寫，上層經方法要求；`suspension_periods` 併入。依法保留統一在 `preservation`，對象從證據快照擴大到店家與帳號。新增保留的一方先鎖同一個店家或帳號列，清除端鎖住該列後不上鎖重讀保留，兩邊才不會交錯。
- 比對與分級集中在 `contentmatch`，位於內容模組之下；它只回報命中，擋下、下架與送審由呼叫端執行。指紋未就緒時照常發布，由背景補比對。

## 取捨與後果

- 換到：一套案件、一套關閉規則，被誤判的店家撤銷後能恢復；新增內容模組不必改 `seller`；已判定違規的複本不會公開。
- 付出：店家可能停在關閉中數週；發布多一次比對查詢，延遲未量測。
- 高信心門檻的誤判率沒有用真實圖片量過。上線前要量，偏高時改成全部送人工。

## 撤銷條件

- 來函必須由權限隔離的團隊處理 → 來函拆成自己的模組。
- 出現沒有逾期自動推進的訂單狀態 → 關閉要設期限。
- 高信心誤判率高到申訴多數成立 → 關掉發布當下的阻擋。
