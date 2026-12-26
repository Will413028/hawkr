# prospect 模組的沿用盤點

從 `seller` 模組搬出（架構修正計畫步驟 9c）。模組現行的規則寫在 `AGENTS.md`。

## 沿用盤點

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 比對鍵存成 4 個單值欄位（`match_email`、`match_phone`、`match_domain`、`match_social`），每家業者每種鍵一個值，合併時輸家的鍵不搬（P2、D15） | 判斷兩筆名單是不是同一家 | 判斷成立；形狀不成立：一家業者有多個 email 或電話，合併丟鍵，輸家的鍵之後再匯入連不到贏家 | MDM 的比對與資料管理：比對規則產生候選配對，由管理員合併或標記「不是同一家」，資料庫只對權威識別碼強制唯一，golden record 保有多個聯絡方式（ADR `2026-10-04-prospect-contact-points-and-matching`；取代 7c 的識別子子表加唯一鍵，Will 2026-10-02 → 2026-10-04） | **聯絡方式清單** `prospect_contacts(prospect_id, kind, value, match_key, is_primary)`：`kind` 是 `EMAIL`／`PHONE`／`WEBSITE`／`SOCIAL`，`value` 是管理員輸入的原值，`match_key` 是解析器推導、帶種類前綴的比對鍵（不具識別力時 NULL）；`public_*`、`match_*` 與 `prospect_identifiers` 刪除。比對鍵不唯一（`prospect_contacts_match_key` 只是查詢用的索引）。某類型有聯絡方式時恰好一個主要的：同類型至多一個由 partial 唯一約束 `prospect_contacts_primary`（`primary_marker`），至少一個由 deferred 自我參照外鍵 `prospect_contacts_has_primary`，所以整批替換、合併帶入時在同一個 transaction 內補齊即可；模組在寫入前以 `model.NormalizeContacts` 檢查（同類型多列時必須恰好一列標主要的，否則 InvalidInput；只有一列時它就是主要的；整批最多 50 個）。Create 與 Update 整批替換（Update 的 `Contacts` 為 nil 保留、空清單清空）。合併帶來的聯絡方式看得見、能經 Update 移除。`TestExactlyOnePrimaryContactPerKindIsEnforcedByTheDatabase`、`TestUpdateProspectReplacesTheContactListAndKeepsOmittedFields`、`TestMergeUnionsContactsAndRepointsDistinctPairs`。Migration `prospect_contacts` 的 backfill：`public_*` 成為各類型的主要聯絡方式；識別子裡沒有被它們認領的鍵（合併帶來的）成為非主要的聯絡方式（該類型沒有主要的時補一個），共用平台的網域鍵不帶入（`TestProspectContactsMigrationBackfillsExistingProspects`） |
| 「只比對非 ARCHIVED」的 T2 述詞（`status <> 'ARCHIVED'`） | 封存的業者不該擋新的匯入 | 成立 | 比對範圍由「進行中」（ACTIVE 與 CONVERTED）決定，不再由資料庫的唯一性表達 | **「live」只剩兩個用途（8h-1，ADR D1、D3）**：統編的 partial UNIQUE（`WHERE tax_id IS NOT NULL AND live`）與比對的範圍（`SharedKeyHolders` 只看 live 的列）；`prospects.live` 仍是 `status <> 'ARCHIVED'` 的 generated column，識別子的複合 FK 與 `prospects_live_key` 隨 `prospect_identifiers` 刪除。封存的業者不再被比對、聯絡方式留著；還原時再比對一次：統編被拿走回 FailedPrecondition，比對鍵被進行中的業者佔走回 `PROSPECT_MATCH_FOUND`，確認不是同一家才還原（`TestArchiveNeedsTheCurrentVersionAndYieldsTaxIDAndMatching`）。**沒採用**封存時刪聯絡方式、還原時由 public_* 重算：合併帶來的聯絡方式沒有來源欄位，重算會丟 |
| `status <> 'ARCHIVED'` 的統編 partial UNIQUE（T1）與 `ClearLoserProspectTaxID`／`CarryProspectTaxIDToWinner` 的順序規則 | 統編是權威識別碼 | 成立 | 同上 | 統編留在 `prospects.tax_id`（它是業者的屬性，不是聯絡鍵），partial UNIQUE `WHERE tax_id IS NOT NULL AND live`；合併時輸家的統編在封存時一併清掉、贏家沒有才收下（`ArchiveMergedLoser` 先於 `CarryProspectTaxID`，兩列都 live 時同一個號碼不能並存，`TestMergeTaxIDAndPathCompression`）；格式 8 位數字由 Go 與 CHECK 各擋一次；建立撞到統編回 AlreadyExists，修改與還原回 FailedPrecondition，都帶 reason `PROSPECT_TAX_ID_HELD` 與 metadata `prospectIds`（持有者的 ID），句子依操作與持有者的狀態；同一個統編的寫入在檢查之前取交易級 advisory lock 排隊（統編沒有 aggregate 列可鎖），應用層的檢查就是權威；確認不是同一家也繞不過它（`TestTaxIDIsUniqueAmongLiveProspects`、`TestArchiveNeedsTheCurrentVersionAndYieldsTaxIDAndMatching`） |
| P1 解析器 `BuildProspectMatchKeys`（佔位值黑名單、886 換 0、社群 handle 與網域互斥、短網址與貼文路徑丟棄、空鍵不比對） | 匯入來源的實測理由（541 筆「待確認」、347 筆 threads） | 成立 | 保守：不確定的身分寧可空鍵 | **沿用規則、改介面、加共用平台排除（ADR D6）**：`model.ContactMatchKey(kind, value)` 取代 `BuildProspectMatchKeys`（一個聯絡方式一把鍵，帶種類前綴，遷移與 admin 建檔共用）；佔位值、886 換 0、社群 handle 與網域互斥、短網址與貼文路徑丟棄、空鍵不比對的規則逐項不變（`TestContactMatchKey` 沿用舊案例）。網站欄位的 host 落在共用平台清單（`prospectSharedHosts`：`linktr.ee`、`pinkoi.com`，含子網域）時沒有鍵（`TestSharedPlatformWebsitesAreNotMatchKeys`）；清單只有匯入資料裡已知的兩個，新的共用平台出現時加進清單。社群平台表與既有規則不變 |
| 公開 email 給 vendor portal：`ProspectContact(id)`（在呼叫方的 transaction 內 `FOR SHARE`） | 有 agent 模組要業者的公開聯絡方式 | 不成立：agent 模組已隨 A9-D1 刪除，正式程式沒有呼叫方 | 沒有呼叫方的讀取介面就刪掉 | 刪（步驟 9c）：方法、型別、query 與測試。主要聯絡方式與原值保存由 `TestProspectReturnsTheMarkedPrimaryContactAsEntered` 守 |
| `prospect_id` 是 IDENTITY（BIGINT） | ai-service 以 BIGINT 存 | 不成立：ai-service 已不在 repo | 應用層產生的 UUIDv7 | 照搬：換 uuid 屬於階段 C（架構修正計畫步驟 9 的共同做法） |
| `converted_store_id` 的外鍵 | 轉換寫入的店家必須存在 | 成立 | 跨模組的參照由寫入時向擁有者檢查 | 外鍵拿掉；`ConvertProspect` 在交易內問 `seller.CurrentStoreExists`（不上鎖，和搬遷前相同），一店一業者仍由 `prospects_converted_store` 守 |
| 統編對帳是一句跨 `prospects`、`kyc_applications`、`stores` 的 join | 要找出同統編而沒被認領的店家 | 成立 | 同一資料庫讀擁有者發布的 view；跨模組邊界時向擁有者分批查詢 | 改：分批 500、一次最多掃 5,000 筆，向 `seller.TaxIDStores` 問；不發布 `pub_*`，避免統編對所有模組的 SQL 可見 |
| 整列 `version` 樂觀鎖、狀態 ACTIVE／ARCHIVED／CONVERTED、合併與「不是同一家」配對 | 多位管理員同時維護名單 | 成立 | 同（etag 加 golden record 合併） | 照搬 |
| 圖片以 `media` 的資產 ID 引用，換掉、封存、合併時 `MarkDeleted` | 公開圖片要能回收 | 成立 | 擁有者在自己的交易裡宣告釋放 | 照搬；`prospect` 依賴 `media` |
| 名單關鍵字用 ILIKE、無索引 | 名單在數千列以內 | 成立 | 同；超過 1 萬列或 p95 超過 200 ms 加 pg_trgm GIN | 照搬 |
| 業者的個資（INDIVIDUAL 的聯絡方式、`research_summary`）無限期保留 | 公開刊登的商業聯絡資訊，用於 B2B 開發，封存後仍要查重複與還原 | 成立 | 依蒐集目的訂保存期限 | 照搬；BD 名單法務審查或開發聯繫自動化時重看 |
| 加權搜尋 `SearchSellerProspects` | ai-service 自己算分排序 | 不成立：唯一呼叫方已不在 repo | 沒有呼叫方就刪 | 刪（步驟 9c）：`SearchProspects`、查詢與 legacy 轉接 |
| `prospect_categories_category` 索引（依分類 ID 找業者） | 有查詢以 `category_id` 篩選 | 不成立：唯一的使用者是已刪的搜尋 | 沒有查詢使用的索引就刪 | 刪（步驟 9c）：現有查詢都以 `prospect_id` 讀分類 |
| `ProspectArchived`、`ProspectMerged` 事件 | agent 模組清理邀請 | 不成立：沒有訂閱者 | 不發沒人收的事件 | 刪（步驟 9c） |

## 傳輸層的沿用盤點

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 後台身分與授權：Cloudflare Access 身分加 `adminperm`，權限名稱 `seller.prospect*` | 後台 RPC 要逐支授權 | 成立 | 同 | 不變：proto service、權限宣告與名稱都不動 |
| keyset 分頁與不透明 `page_token`（游標是 (業者, 店家)、(更新時間, 業者)、(左, 右)） | 清單會持續增長 | 成立 | AIP-158：頁可以少於 `page_size` 甚至是空的，以 `next_page_token` 判斷是否結束 | 對外形狀不變；統編對帳到掃描上限時可能回空頁加 `next_page_token` |
| 錯誤：`apperr` 與 `ErrorReason`、欄位路徑 | client 依 reason 與欄位呈現 | 成立 | 同 | 不變 |

## 與 seller 模組裡的做法的差異

- schema 由 `seller` 改為 `prospect`，不搬資料。
- `converted_store_id` 沒有外鍵。
- 不發事件；沒有 `SearchSellerProspects`（legacy 介面回 Unimplemented）。
- 統編對帳改成分批查詢，單次請求有掃描上限。
- 文案的 key 由 `seller.prospect.*` 改為 `prospect.*`，句子不變。
