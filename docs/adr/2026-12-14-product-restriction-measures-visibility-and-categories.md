# 商品限制措施：買家可見性是內嵌的單一標準條件，政策類別用單一適用表，措施只收申覆

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-28 至 2026-12-04；D31、D32、D35、D38，本 ADR 整理成文） |
| 領域 | catalog |
| 日期 | 2026-12-14 |
| 影響範圍 | `backend/internal/modules/catalog`（`db/queries` 的買家面查詢、arch lint）、`backend/internal/arch`、`api/hawkr/**/policy_category.proto`、`backend/internal/platform/policy`、`backend/internal/platform/contentkind`、`backend/internal/modules/seller`（措施、認定）、`backend/internal/modules/moderation`、admin 措施對話框、`backend/docs/modules/catalog.md`、`backend/docs/modules/moderation/measures.md` |
| 相關 | ADR `2026-11-24-catalog-from-scratch-design.md`（D7）、`2026-12-06-seller-governance-consolidated.md`、`2026-12-14-evidence-snapshots-owner-module-and-preservation-registry.md`；原 B4 計畫 D31、D32、D35、D38（計畫已刪除，經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史） |

## 脈絡

商品要能被限制措施下架（D7：可見性是賣家狀態、無生效的 seller 措施、店家可曝光三者的交集，措施不寫進商品狀態欄）。B4-5 把這個規則落地時有三個問題：買家面的每個查詢各自 join 曝光與措施，已經在兩處漏掉；措施的政策類別沒有商品專屬的值；措施要不要像舊 seller 治理一樣有限期改正。

- 外部：DSA 依每則內容的決定附類別；網路調查（2026-11-28）顯示業界平台下架的救濟是申覆，不是限期改正。
- 繼承：模組只經 `pub_*` 函式讀 seller 的資料，由 arch 測試機械檢查；單體規則禁止用 DB 函式承載業務規則（規則 2、6）；仍成立。
- 繼承：措施永不刪除（稽核與 DSA 透明度資料庫的基礎）；仍成立。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：單一可售性判斷，前台、購物車、結帳共用，結帳在提交點再算一次（Shopify、Amazon 的 buyability）；DSA 與 Meta／YouTube 的單一 taxonomy 依 surface 過濾 | 要有機制擋住有人繞過單一定義 | 採用（形狀見決策） |
| 可見性放 SQL 函式 `buyer_visible_products(at)` | 違反單體規則 2、6（DB 函式承載業務規則）；內聯與否影響列表效能 | 否決（Will 2026-11-28 改選內嵌條件） |
| 可見性放 view | view 不能帶時間參數，測試無法注入時鐘，與 `pub_exposable_stores(at)` 介面不合 | 否決 |
| 每個查詢照抄謂詞，靠字串比對 lint | 就是現況，已證明會漏 | 否決 |
| 事件維護的 `buyer_visible` 旗標 | 店家曝光依時間，旗標要翻轉與對帳 job，產生「已下架仍可見」的窗口 | 否決（D38）；觸發：引入獨立搜尋索引時重議 |
| 措施有 REMEDIATION（限期改正） | 業界平台的救濟是申覆，沒有限期改正 | 否決（D32） |
| 商品專屬的政策類別值 | 原例子已有對應值（FOOD_SAFETY、PROHIBITED_GOODS、MISLEADING_INFO、COUNTERFEIT） | 否決（D35，推翻 2026-11-28 的「加商品專屬值」） |
| 各端手抄類別子集（admin 下拉） | 多份清單漂移 | 否決（D35） |

## 決策

- **可見性（D31、D38）**：買家面查詢內嵌單一標準條件文字，arch lint 強制：catalog 的 `db/queries/*.sql` 的每個命名區塊若參照 `catalog.products`，必須使用標準條件，或在 arch 的白名單中（非買家面查詢，每筆附用途）；新查詢預設不在白名單、失敗，逼作者選邊；也擋 catalog 查詢直接 join 曝光或措施的 `pub_*` 函式以外的拼法。措施不寫進商品狀態欄。結帳在扣庫存提交點重判。維持這個形狀，不改事件維護的 `buyer_visible` 旗標。
- **措施救濟（D32）**：只收申覆，沒有 REMEDIATION；措施撤銷後商品依賣家設定的狀態恢復可見，不經重新審核。
- **類別適用（D35）**：不新增商品專屬類別。`policy_category.proto` 的每個值以 option 標示適用的內容種類（`contentkind`），Go `policy`、TS、Dart 的子集都由它生成，刪 admin 手抄清單。商品適用 12 值（FOOD_SAFETY、PROHIBITED_GOODS、UNLICENSED_SALE、MISLEADING_INFO、FAKE_CERTIFICATION、COUNTERFEIT、IP_INFRINGEMENT、FRAUD、OFF_PLATFORM_TRADE、IMPERSONATION、HATE、SEXUAL_CONTENT）；社群內容沿用現行 11 值。伺服器只在 `CONTENT_TAKEDOWN` 新建認定時逐則檢查類別適用每一則的種類；引用既有認定與店家層措施不依種類過濾（累犯升級引用商品認定）。店家層措施的新認定收緊為 12 值（全部扣除 OTHER 與 SPAM、HARASSMENT、HATE、SEXUAL_CONTENT），與 admin 下拉一致。不加 DB 層限制（認定沒有種類欄）。

## 後果

- 接受：每個買家面查詢都帶一段標準條件文字，條件改動要改所有查詢，靠 lint 找出；換得不依賴 DB 函式與內聯行為。
- 接受：DSA statement of reasons 的大類對應延後；觸發：要出透明度報告或服務歐盟用戶。
- 重新評估：引入獨立搜尋索引時重議 `buyer_visible` 旗標；店家層措施需要商品以外的種類過濾時給認定加種類欄。
