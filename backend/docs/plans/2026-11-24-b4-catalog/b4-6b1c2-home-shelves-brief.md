# B4-6b1 首頁貨架的資料來源簡報（D66–D68）

範圍：website 首頁（`website/features/home/homeSnapshot.ts`、`website/lib/api/home-bootstrap.server.ts`）的商品貨架：編輯推薦、新上架、本週優惠、產地專區與七個探索貨架。推薦店家（`SuggestRecommendedSellers`）與動態（公開貼文）的讀取不變，只改成由首頁區塊決定位置。快照 commit `99a9cfae3`。

## 前提題：這段程式是否排定重寫、搬移或刪除

計畫裡碰首頁的原本只有 6b1c2（`rg -n "home" backend/docs/plans/2026-11-24-b4-catalog.md`），沒有被後續步驟丟棄的重工。本簡報把首頁移到新步驟 6b1e。

## 現況的設計問題（讀程式碼，標推論者除外）

1. 貨架寫死在 website：分類以中文名稱比對（`match: { category: "蔬菜" }`）、hashtag 寫死「聚餐」。七個探索貨架有六個指向生鮮分類，新分類樹（`taxonomy-draft.md`，一般電商、不放食品）沒有這些分類；第七個「聚餐」靠的 hashtags 已從卡片拿掉（6b1c1）。推論（未跑查詢）：七個都已是空的。
2. 全部貨架從「最新 100 筆」（`getCachedProductsFirstPage(100)`）在前端篩，不夠時 `cycleProducts` 位移重複填滿；商品一多，舊一點的分類與特價商品就不出現。
3. 「編輯推薦」沒有人策展，是熱銷 8 筆接最新商品湊 9 筆。
4. 「產地專區」讀 `origin`，新 catalog 沒有這個欄位（`rg -n -i origin backend/internal/modules/catalog` 只命中錯誤訊息；D17、D63）。

## 業界基線

Shopify：商品集合（collection）分規則集合（smart collection，條件含分類、標籤、劃線價高於售價）與人工集合（manual collection，指定商品與順序）；首頁由區塊組成，區塊指向集合，商家在後台改。momo、PChome、Amazon 的首頁是營運後台管理的版位，加上演算法貨架（熱銷、新品、特價），每段各自在伺服器查詢並快取。專案前例：推薦店家先用規則排序、人工置頂排在 A11（ADR `docs/adr/2026-10-03-recommended-sellers-scoring.md`）。

## 決定

- **D66 首頁區塊與商品集合（照基線）**：catalog 擁有商品集合（規則集合存 `ProductFilter`＋排序；人工集合存商品清單；`ListProducts` 可帶集合；`ProductFilter` 加 `on_sale`）；discovery 擁有首頁區塊（有序，每段指向集合、推薦店家或貼文，附標題與文案），一支 RPC 回區塊與各段第一段商品；admin 編輯兩者；website 只渲染。
  - 歸屬：集合是商品的篩選與排序，資料與可曝光規則在 catalog（D38 可見性單一定義）；首頁版位混合店家與貼文，屬於 discovery（已擁有推薦店家）。
  - 失敗條件：營運實際上不會改首頁，後台編輯沒人用。作品集要展示營運面，所以不視為成立。
  - 特價貨架原本依「省下金額」排；`ProductSort` 沒有折扣排序，規則集合先依銷量。要依折扣排時另加排序，需要維護折扣欄位與索引。
  - 可逆性：新增的模型與契約，上線前不受相容性約束。
- **D67 產地**：不做。平台是一般電商，食品原產地標示規定不適用，一般商品的原產地只在跨境時需要。產地專區刪除、商品不加欄位。
- **D68 切換方式**：直接替換（部署不在線：根 `AGENTS.md`「上線前不受相容性約束」），6b1 合併時首頁已讀首頁區塊，不保留舊讀取當過渡。代價：6b1 這一批變大，多一個子步驟 6b1e。

## 約束帳

| 約束 | 推離基線？ | 分類 | 來源 |
|---|---|---|---|
| 平台不賣食品 | 是（不做產地） | REAL（產品範圍 ADR） | ADR `2026-10-27-general-ecommerce-scope-cut`、`taxonomy-draft.md` |
| 首頁文案改動要 Will 同意 | 否（只影響 6b1e 開工順序） | REAL（repo 規則） | 根 `AGENTS.md`「UI 改動」 |
| 6b1 一批的大小 | 否 | SELF-IMPOSED | 計畫 B4-6b1 |
| 沒有後台策展工具 | 否（本步一起做） | SELF-IMPOSED | — |

## 範圍外

生鮮時期的其他殘留（admin 商品頁、Banner 編輯器、`dev_seed.go`、assistant 文案與測試資料、seller 測試假資料；搜尋：`rg -l "生鮮|產地|蔬菜|水果|海鮮|肉品|肉類|蛋奶|農產|小農|冷凍|冷藏|溫層" website admin/src backend/internal -g '!*.gen.*'`）另列待辦，不併入本階段。

## 初版首頁區塊（seed，已決 2026-12-09 Will 同意草稿）

| # | 種類 | 集合 | 標題 zh-TW / en | 介紹 zh-TW / en |
|---|---|---|---|---|
| 1 | 人工集合 | 編輯推薦（空集合時不顯示） | 編輯推薦 / Editor's picks | 這週我們挑的好物 / Handpicked this week |
| 2 | 規則集合 | 全部可曝光商品，最新排序 | 新上架 / New arrivals | 剛上架的商品 / Just landed |
| 3 | 規則集合 | `on_sale`，銷量排序 | 限時優惠 / On sale | 有折扣的商品，售完為止 / Discounted while stocks last |
| 4 | 推薦店家 | 既有推薦店家排序 | 推薦店家 / Featured shops | 值得逛逛的店家 / Shops worth a visit |
| 5 | 規則集合 | 分類：女裝男裝＋鞋包配件 | 穿搭選品 / Fashion | 上衣、鞋包一次逛 / Tops, shoes and bags |
| 6 | 規則集合 | 分類：3C 電子 | 3C 新品 / Tech | 手機、耳機與周邊 / Phones, audio and accessories |
| 7 | 規則集合 | 分類：居家生活＋廚房餐具 | 居家好物 / Home & kitchen | 讓家裡更好住 / For a better home |
| 8 | 規則集合 | 分類：運動戶外 | 運動戶外 / Sports & outdoors | 動起來需要的裝備 / Gear to get moving |
| 9 | 貼文 | 公開貼文 | 店家動態 / From the shops | 店家的最新消息 / Latest from sellers |

多分類區塊用 `ProductFilter.category_ids`（多值為 OR）。
