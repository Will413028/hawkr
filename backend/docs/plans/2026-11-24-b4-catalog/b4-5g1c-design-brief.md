# B4-5g1c 設計簡報：重刊比對的措施來源、連帶撤銷與判定歸屬

狀態：定稿 2026-12-06，Will 全照建議。與計畫 `../2026-11-24-b4-catalog.md` 不一致時以計畫為準；本簡報修訂 D47、D50–D52、D54 的部分內容（見「終態」）。

結論先講：g1c 接不上現有模型，不是 g1c 的需求錯，而是**措施「為什麼存在」（來源）在 seller 裡沒有統一的表示**。現在有三種來源各用一套欄位與一段手寫的連帶撤銷程式，重刊比對是第四種。治本做法是把措施的衍生來源型別化（一個欄位組、一條連帶規則、一個連帶撤銷原因），把待審判定的生命週期搬回擁有措施與認定的 seller，`contentmatch` 只做業界 HMA 的「bank＋比對」，不擁有處置與案件。

## 1. 前提題

**要改的程式是否排定重寫、搬移或刪除？** 否。要動的是 `seller/internal/measure`（17 個非測試檔，3527 行含測試，量測：`wc -l`）、`platform/contentmatch`（g1a 剛建）、`catalog`、`social`、`reviewqueue`，全部已在單體裡、是終態位置；B4-6 只刪 gateway 舊路由，不碰這些（計畫 B4-6 範圍）。所以這裡的設計就是終態設計，不能用「之後會重寫」當理由先打補丁。

**現有需求與設計本身哪裡有問題**（逐條在程式裡核對；「錯」表示原先的問題描述不成立）：

| # | 發現 | 核對結果 |
|---|---|---|
| P1 | 自動措施只透過 `CitedFindingIDs` 連回原措施；原措施→自動措施的連結只存在 `match_reviews.bank_entry_id` | **成立**。`CreateContentMatchInTx` 只放 `Violation.CitedFindingIDs`（`seller/internal/measure/create.go:375-395`）；`match_reviews.bank_entry_id ... ON DELETE SET NULL`（`platform/contentmatch/db/schema.sql:30`），撤銷時刪條目（`contentmatch/AGENTS.md` 不變量第 1 條）。原措施撤銷後，連結就沒了 |
| P2 | 撤銷原因不合用 | **成立**。原本的認定與來源連帶撤銷原因（`seller/internal/model/governance.go:61-63`）各自綁死一種關係，由 `revoke.go:239` 的兩組清單寫入；認定的撤銷原因沒有連帶值（`seller/db/schema.sql:320`） |
| P3 | 確認時要把人工認定掛到系統作者的措施上；violations 需要 `origin_measure_id`、`created_by_admin_id` | **部分錯**。兩欄都已存在且 NOT NULL（`schema.sql:306-307`），確認的管理員本來就能當作者、自動措施當 origin（FK `violations_origin_measure_fkey` 指向 `measure_findings`，`schema.sql:614-616`）。真正缺的是「措施建立後追加認定」的入口與修訂紀錄，不是資料欄位 |
| P4 | 跨內容種類命中與「沿用原認定類別」衝突 | **成立**。`findingAppliesToContents` 要求類別適用每個內容種類（`create.go:236-246`），測試 `TestTakedownFindingMustApplyToEveryContentKind`（`create_test.go:10`、`seller/takedown_integration_test.go:77`）守著；bank 不記原認定類別適用哪些種類 |
| P5 | 貼文沒有上架狀態，「待審擋上架」只對商品成立 | **錯**。`social.posts.status IN ('DRAFT','PUBLISHED','UNPUBLISHED')`（`social/db/schema.sql:27`），貼文有「變成公開」的轉換，同一規則可套用 |
| P6 | admin 放行自動下架沒有入口；`Revoke` 要管理員版本與手動原因 | **成立**。`Revoke` 要求 `ExpectedVersion` 與 `ManualRevokeReasonValues`（`revoke.go:29-38`）；而且 `measures_revoked_check` 要求撤銷一定有 `revoked_by_admin_id`（`schema.sql:537-540`），`measures_admin_check` 要求它為正（`:542-546`），認定同樣（`violations_revoked_check` `:322-325`、`violations_admin_check` `:326`），系統無法撤銷——D54 的型別化作者只做到建立，沒做到撤銷 |
| P7 | 判定 RPC 放哪：`contentmatch` 是平台套件，不能依賴模組 | **成立**。`internal/arch/modules.go:16` `"contentmatch": {}`；判定要建認定、撤措施，只有 seller 能做 |
| P8 | catalog→seller 的鎖順序和 lockorder 衝突；contentmatch 不在 lockorder | **前半成立、後半錯**。順序是 `seller` 在 `catalog` 前（`platform/lockorder/lockorder.go:39-40`），catalog 鎖了商品再呼叫 seller 建措施會違規；`contentmatch` 已在表內（`lockorder.go:62`，倒數第二，最後是 `preservation`） |

另外兩個沒被列出、但同根的問題：

- P9：措施已有三個各自為政的來源欄位：`source_measure_id`（只限 `LINKED_ACCOUNT`，`schema.sql:505`）、`source_case_id`（`schema.sql:478`）、`source_authority_order_id`（`schema.sql:492`），加上認定連結 `measure_findings`。連帶撤銷只對其中兩種手寫（`citingMeasures`、linked，`revoke.go:142-160,239`）。g1c 若再加一種，第四套程式就出現了——這是 P1、P2、P6 的共同根因。
- P10：`seller.measures.basis` 欄位已被「法律／契約依據」（`VIOLATION|RISK|CONTRACT`，`schema.sql:496`）佔用，對應 DSA Art.17(3)(d)(e)。新的「衍生來源」概念不能塞進同一欄，要另立名稱（下稱 derivation）。

## 2. 業界基準

標示：**〔已查〕** 前一份簡報 `b4-5g-brief.md` 2026-12-04 網路查證過的；**〔記憶〕** 本次未重新查證、出自訓練知識，Will 若要以它定案需再查。

| 系統 | 怎麼建模 | 對 g1c 的意涵 |
|---|---|---|
| Meta HMA（Hasher-Matcher-Actioner） | 〔已查〕bank 存已處置內容的雜湊，新內容比對，每個 bank 設命中後的動作。〔記憶〕HMA 本身不擁有案件或處置紀錄：動作是呼叫平台自己的執法系統（webhook／action hook），比對結果是一筆 match 記錄，處置與覆核在平台端 | `contentmatch` 只該有 bank、比對、match 記錄；待審與判定屬於執法系統（seller） |
| YouTube Content ID | 〔已查，審查者提供：support.google.com/youtube/answer/107012、/answer/106990〕claim 是「reference × 上傳影片」的紀錄；停用 reference 時由擁有者**選擇**是否一併釋放它產生的 claim，釋放原因清單有對應值；〔記憶〕dispute → appeal 兩段救濟 | 借用的是「claim 持久指向 reference」（不能 SET NULL）；**不**借用連帶語意——Content ID 讓權利人選，因為停用 reference 不代表原內容被判定不違規。hawkr 一律連帶撤銷是產品決定（Will 2026-12-06），理由是公平，DSA Art.20(4)（申訴成立應無不當延遲撤回決定）未查證、只作參考：原處分被撤銷代表原內容不違規，靠它衍生的重刊處分失去依據 |
| DSA Art.17 理由說明 | 〔記憶，條號已在前份簡報引用〕(3)(b) 事實與情況、(3)(c) 是否使用自動化手段、(3)(d)(e) 法律或契約依據；〔已查，審查者提供：transparency.dsa.ec.europa.eu/page/api-documentation〕透明度資料庫分 `automated_detection`（布林）與 `automated_decision`（fully／partially／not）兩欄 | 現有單一 `automated` 布林（`schema.sql:543`）表達不了「自動偵測、人工決定」（低信心經管理員確認），要拆兩欄（見 Q3）；「依據」（已有 `basis`）之外，還要能說出「因比對到哪一個已處置的內容」——需要結構化的來源指標 |
| DSA Art.20 申訴處理 | 〔已查 20(6)〕申覆不得完全自動決定；〔記憶〕(4) 申訴成立時應無不當延遲地撤回決定 | 原措施申覆成立 → 衍生的自動措施也要撤回，不能留著等人工發現 |
| eBay VeRO／Amazon repeat infringer | 〔已查〕重刊被移除的內容本身是違規並計入帳號；〔記憶〕權利人撤回通知或申覆成立時，相關的違規紀錄（strike）一併移除 | 確認後新增的認定，原措施被撤銷時也要連帶撤銷 |
| CloudTrail `userIdentity.type` | 〔已查，D54 簡報〕型別化的行為者（IAMUser、AssumedRole、AWSService…） | D54 只套在建立；撤銷、判定也有系統或連帶的行為者，同一型別要延伸 |
| Kubernetes ownerReferences／W3C PROV `wasDerivedFrom` | 〔已查 ownerReferences，D46〕〔記憶 PROV〕衍生物件記錄 owner，刪除 owner 時依政策串連處理；一種機制涵蓋所有種類 | 連帶撤銷應是「沿著型別化的衍生邊走」的一條規則，不是每種關係一段程式 |

業界共同形狀：**比對引擎（無狀態於處置）→ match 事件（不可變）→ 執法系統的處置紀錄（帶結構化來源與自動化標記）→ 來源失效時沿衍生邊連帶撤回 → 人工覆核與申訴在執法系統內**。

## 3. 現有機制為什麼存在

- `source_measure_id` 限 `LINKED_ACCOUNT`：B4 前的關聯帳號終止要能「原終止撤銷就連帶撤銷」，當時只有這一種衍生，所以用 CHECK 綁死（`schema.sql:505`）。
- 認定連帶撤銷：措施引用的認定被撤銷時，引用它的措施失去依據，必須一併撤銷；來源連帶撤銷是關聯帳號終止的對應情境。兩者分開是因為當時只有兩種連帶，且客戶端用它顯示不同文案（`website/features/seller/measures/measureDisplay.ts`）。
- `source_case_id`、`source_authority_order_id`：記錄「這個措施是從哪個檢舉案件／來函產生」的**輸入來源**，撤銷案件或來函不會撤銷措施——它們是追溯用，不是衍生。這個區分是對的，要保留。
- `contentmatch.match_reviews` 放在平台：g1a 為了讓 `reviewqueue` 能讀到待辦而先建；當時判定流程尚未設計（`contentmatch/AGENTS.md`「不負責」：人工待審結案由後續步驟負責）。
- 撤銷必須有管理員：建立時只有人會建措施；D54 改了建立，撤銷沿用舊假設。

## 4. 決策

### Q1 措施的衍生來源怎麼表示

- A 補丁：把 `CONTENT_MATCH` 加進 `source_measure_id` 的 CHECK，另加 `match_event_id`。失敗條件：`source_measure_id` 的語意與 `termination_ground = LINKED_ACCOUNT` 綁在同一個 CHECK，要再拆；連帶程式仍是每種一段。
- **B 型別化衍生（建議）**：`seller.measures` 把 `source_measure_id` 改名為 `derived_from_measure_id`，加 `derivation TEXT CHECK (derivation IN ('LINKED_ACCOUNT','CONTENT_MATCH'))`；CHECK：`(derived_from_measure_id IS NULL) = (derivation IS NULL)`、`(derivation IS NOT DISTINCT FROM 'LINKED_ACCOUNT') = (termination_ground IS NOT DISTINCT FROM 'LINKED_ACCOUNT')`、`derivation IS DISTINCT FROM 'CONTENT_MATCH' OR kind = 'CONTENT_TAKEDOWN'`。FK 指向原措施、不 SET NULL，原措施永遠存在（措施不刪，只撤銷）。既有索引一起改：`measures_source`（`schema.sql:556`）改建在 `derived_from_measure_id`；唯一索引 `measures_linked_source`（`:560`，每個來源對每個帳號只一筆生效的關聯終止）加 `AND derivation = 'LINKED_ACCOUNT'`，否則同一來源衍生第二筆同帳號重刊下架會撞唯一鍵；重刊的唯一性由 `measure_contents_one_enforced` 與 `measures_request_system` 守。不另開 `match_event_id`：系統建立時 `request_id` 已是比對事件 ID（`create.go:382`；`schema.sql:533,550`）；管理員確認低信心時 `request_id` 是管理員的冪等鍵，比對事件經 `seller.match_reviews(match_event_id, measure_id)` 連到措施。每筆 `CONTENT_MATCH` 衍生措施必有一筆 review 指向它，由建立入口保證、integration 測試守。`source_case_id`、`source_authority_order_id` 不動（輸入來源，不衍生）。失敗條件：一個內容同時命中多個來源時只能記一個 parent——取 PDQ 距離最小者，其餘記在 match 事件裡；若營運需要「任一來源撤銷都不連帶，全部撤銷才連帶」，B 不夠。
- C 邊表 `measure_derivations(child, parent, kind, ref)`，多 parent。失敗條件：多 parent 的連帶語意（任一或全部）要另定，現在沒有需求，是推測需要。
- 衍生措施與 bank（S5）：衍生措施（自動 X、確認低信心建的措施）**也登記進 bank**，否則只抓得到第一層重刊。條目與命中一律指**根來源**：條目存 `root_measure_id`（X 的條目存 X 的 `derived_from`；非衍生措施存自己），命中後新措施的 `derived_from = root_measure_id`，不形成鏈。理由：連帶只需一層（根撤銷→所有衍生）；若成鏈，放行中間誤判的 X 會錯誤連帶後代。X 被放行或撤銷只移除 X 自己的條目；Will 2026-12-06 決定：同時把「match event 命中 X 的 bank 條目」的衍生措施 Y 的 review 重開（以 match event 查得），由人重判 Y，不自動連帶。`applicable_kinds` 由根措施主認定的類別算；X 與確認新增的認定都沿用根的類別，結果一致。
- 推翻條件：出現一個措施需同時衍生自多個措施的真實案例 → 改 C。可逆性：B→C 是加表搬資料，低成本；上線前改名欄位成本只在 seller 內部與 sqlc 生成檔。
- 限制帳：「沿用 `source_measure_id` 名稱與 CHECK」＝SELF-IMPOSED（既有程式）；「措施永不刪除」＝現有不變量，保留（不刪才有稽核與 DSA 透明度資料庫的基礎）。

### Q2 連帶撤銷的機制與原因值

- A 再加一個原因 `MATCH_DERIVATION_REVOKED`。失敗條件：每加一種衍生就加一個 enum 值、改 proto 與三端；原因值在編碼「關係種類」，那其實已經存在 `derivation`／`measure_findings` 裡，重複表示。
- **B 統一（建議）**：措施與認定的撤銷原因都以單一 `CASCADED` 取代原本兩個連帶撤銷原因；加 `revoked_cascade_from_measure_id`（觸發這次連帶的根措施）。撤銷作者改成型別化 `revoked_by`（D54 的 `MeasureActor` 延伸到撤銷：管理員 ID｜系統原因｜連帶時沿用根措施的作者，CHECK 與建立同形）；`measures_revoked_check`、`measures_admin_check`（`schema.sql:537-546`）與 `violations_revoked_check`、`violations_admin_check`（`:322-326`）一起改成 `num_nonnulls(revoked_by_admin_id, revoked_system_cause) = 1`（撤銷時）。連帶規則一條：撤銷措施 M 時，(1) 以 `derived_from_measure_id = M` 找衍生措施；(2) 若連同認定撤銷，以 `measure_findings` 找引用這些認定的措施；(3) 這些措施若自己建立過認定（含 Q3 確認新增的），認定也以 `CASCADED` 撤銷；遞迴到不動點，一個 transaction 內完成。顯示文案由 `revoked_cascade_from_measure_id` 與該邊的種類決定（join 得到），不靠原因值。
- 失敗條件：如果法規或客戶端要求「原因」欄位本身就要分辨連帶種類（例如 DSA 透明度資料庫的欄位是固定 enum），B 要在輸出時對映；〔記憶〕DSA 透明度資料庫的 statement 欄位是 decision ground 與 automated 旗標，不要求連帶種類，所以目前不成立。
- 推翻條件：上述欄位要求被查證為真 → 保留 B 的結構，只在輸出層加對映，不回到 A。
- 可逆性與成本：契約改動，舊有兩種連帶撤銷原因牽動約 39 個檔（量測，repo 根目錄；pattern 不同會得 37–42），含 `api/hawkr/admin/seller/v1alpha1/{governance,measure}.proto`、`api/hawkr/seller/v1alpha1/seller.proto`、admin、website；App 端照 proto 生成。上線前無相容性約束（repo AGENTS.md），一次換掉。
- 限制帳：既有兩個原因值與文案＝SELF-IMPOSED；「申覆不得完全自動決定」（DSA 20(6)）＝REAL，但連帶撤銷是撤回不利決定，不是申覆裁決，不受限。

### Q3 確認與放行：判定的動作落在哪裡

- 高信心（已有自動措施 X，`derivation = CONTENT_MATCH`）：
  - 確認：在 X 上追加一筆認定（類別、嚴重度沿用來源措施的主認定，作者是確認的管理員，`origin_measure_id = X`），X 寫一筆管理員作者的修訂。不另建措施（內容已下架，避免兩個措施指同一內容，`measure_contents_one_enforced` 也不允許）。
  - 放行：以 `revoked_by = 管理員`、原因 `ADMIN_CORRECTION` 撤銷 X，由判定入口在 seller 內部呼叫，不經 `Revoke` 的手動原因與版本檢查（判定以待審列鎖序列化，見 Q4）。
- 低信心（沒有措施）：確認＝管理員建立新措施（`CONTENT_TAKEDOWN`、新認定、`derivation = CONTENT_MATCH`、`derived_from = 來源措施`）；放行＝只結案。
- 自動化揭露（S4）：`measures.automated` 拆成 `automated_detection BOOLEAN` 與 `automated_decision TEXT CHECK IN ('FULLY','PARTIALLY','NOT')`，對齊 DSA 透明度資料庫。高信心 X：true／FULLY，經確認後修訂為 PARTIALLY；低信心確認建的措施：true／NOT；一般管理員措施：false／NOT。CHECK（取代 `measures_admin_check` 中 `schema.sql:543` 的 `(system_cause IS NOT NULL) = automated`）：`system_cause IS NOT NULL` ⇒ `automated_detection AND automated_decision IN ('FULLY','PARTIALLY')`；`system_cause IS NULL` ⇒ `automated_decision = 'NOT'`。兩欄只在內部，不進 proto，等 DSA 觸發（D35）再對外。放在 g1c-1（同表同 migration）。
- 類別適用（P4）的治本：不在確認時開例外，而是**在比對時就只比對類別適用新內容種類的條目**。bank 條目登記時存 `applicable_kinds`（來源措施主認定的類別所適用的內容種類，由 `policy.Category.AppliesTo` 算出），`Candidates` 依新內容種類過濾。守門測試不必改，跨種類命中只在類別允許時發生。失敗條件：營運想抓「同圖從商品轉貼成貼文」但類別不適用貼文——那時需要的是新類別，不是例外。
- 限制帳：「點數需人確認」（D51）＝SELF-IMPOSED 但有理由（避免無人參與的升級，DSA 23 的意圖要件），保留；「類別要適用每個內容種類」＝SELF-IMPOSED 的政策表，但它是類別語意的單一來源，應保留而非繞開。

### Q4 待審（review）的生命週期與擁有者

- A 維持 `contentmatch.match_reviews`，判定 RPC 放 httpapi 協調 seller＋contentmatch。失敗條件：結案狀態與措施狀態分屬兩處，原措施撤銷、賣家申覆成立、管理員判定三條路要互相通知；`BANK_ENTRY_REVOKED` 的結案已是這種補洞。
- **B 搬到 seller（建議）**：`contentmatch` 留 `bank_entries`、`Candidates`、PDQ／標題計分，另把每次命中寫成不可變的 `contentmatch.match_events`（候選條目快照：`source_measure_id`、距離、Jaccard、內容參照；不 FK 到 bank 條目，條目刪了事件仍完整）——這對應 HMA 的 match 記錄。待審 `seller.match_reviews(id, match_event_id, source_measure_id FK, content_kind, content_id, auto_measure_id NULL, status OPEN|RELEASED|CONFIRMED|VOIDED, due_at, version, closed_by MeasureActor)`。`VOIDED`＝自動措施或來源措施被撤銷（含申覆成立）時在同一 transaction 由連帶規則結案。seller 透過既有的 `pub_review_items`（`seller/db/pub.sql`，已有）發布，`reviewqueue` 不再讀 contentmatch（刪 `PlatformPubDependencies` 那一列，`arch/modules.go`）。判定 RPC 在 admin seller service（`ResolveMatchReview{id, expected_version, decision}`）。
- C 用 moderation 案件。失敗條件：moderation 依賴 seller（`modules.go`），反過來 seller 要擋上架時查不到；而且檢舉案件是 Art.16 通報流程，語意不同。
- 擋上架：catalog（商品切 `ACTIVE`、已上架改圖改標題）與 social（貼文切 `PUBLISHED`、已發佈改圖）都問 seller「此內容有沒有 OPEN 待審或生效中的下架」（catalog、social 都已依賴 seller）。逾期不自動放行（D52 保留）。
- 推翻條件：待審量讓 2 個工作天常態逾期 → 低信心改「先公開、事後審」（Meta 模式），表不用改，只改擋的規則。可逆性：B 的表搬回平台是中等成本。g1a 的 migration `20261205100000_contentmatch_bank_and_reviews.sql` 已在 `origin/dev`（`60265363f`；量測：`git branch -r --contains 60265363f`），要以 forward migration 刪 `match_reviews` 與 pub，不改舊 migration。牽動約 26 個檔含測試（量測：`rg -l "match_reviews|pub_review_items|OpenReview|ReviewStatus|contentmatch" backend/internal/modules/reviewqueue backend/internal/httpapi/reviewqueue backend/internal/app backend/internal/platform/contentmatch backend/internal/arch | wc -l`；審查者算約 17 個非測試檔），含 reviewqueue 的 `db/queries/items.sql`、`internal/store`、`internal/model`、`internal/items/items.go` 與 `httpapi/reviewqueue`。未上線，成本是工作量，不是相容性。
- 限制帳：「平台套件不能依賴模組」＝REAL（`internal/arch` 層級，我們自己的規則但是架構守門，不為單一功能破例）；「`match_reviews` 已建在 contentmatch」＝SELF-IMPOSED（g1a 階段安排）。

### Q5 交易與鎖順序

- 順序沿用 D45 的模式：**不鎖列讀取 → 先呼叫下層 → 再鎖自己並重檢**。catalog 的 `MeasureCreated` 訂閱者只以 `FOR NO KEY UPDATE` 鎖商品、不改版本（`catalog/db/queries/products.sql:33-36`），下架在讀取時經 `seller.pub_content_takedowns` 生效，所以高信心不需要特例：
  1. 狀態轉換（如切 `ACTIVE`）：catalog 讀商品與 `version`（不鎖）→ 讀候選（contentmatch，唯讀）→ 有命中則呼叫 seller `AssessRepostInTx`（不鎖 catalog 列；高信心建 X 與 review，低信心只建 review）→ catalog 鎖商品、以讀到的版本重檢 → 無命中或高信心：**套用請求的變更**（Will 2026-12-06：高信心仍寫入 `ACTIVE`，內容由下架措施擋住不可見）；低信心：不套轉換，transaction 提交（review 留下），提交後 handler 回新 `ErrorReason`。
  2. 編輯（已上架改圖、改標題）：Will 2026-12-06 決定**先存編輯，再以存好的內容比對，再下架**：catalog 鎖商品、重檢版本、寫入編輯並提交，同一請求再以新 transaction 讀已存內容、讀候選、呼叫 seller；證據快照取存好的內容（就是被比對的那一版）。低信心時已存的編輯保留，內容擋在 review（同 `ACTIVE` 的擋公開規則）。
  social 同形。contentmatch 排倒數第二，寫 match event 不違反順序。
- 替代：比對改成交易提交後的非同步 job（HMA 原生是非同步）。失敗條件：低信心要「擋上架」就必須同步；非同步只適合 Q4 的推翻情境。
- 限制帳：lockorder 表＝SELF-IMPOSED 但是防死鎖的實質守門，保留；同步擋上架＝D52 的產品決定，SELF-IMPOSED。

## 5. 終態、修訂的決策與子步驟

**終態**：`contentmatch`＝bank＋比對＋不可變 match 事件；seller 的措施帶型別化衍生（`derivation`、`derived_from_measure_id`；比對事件經 `request_id` 或 `seller.match_reviews` 連結）與型別化撤銷者；連帶撤銷一條規則、一個原因 `CASCADED`（措施與認定共用）；待審與判定在 seller，經 `pub_review_items` 進 reviewqueue；catalog、social 在「變成公開」的轉換上問 seller。

**修訂的決策**：D51 的 `automated` 拆兩欄；D47（contentmatch 不再擁有待審，只有 bank＋比對＋事件）；D51（確認在自動措施上追加認定；放行＝管理員撤銷）；D52（待審在 seller、加 `VOIDED`；bank 條目隨措施的規則不變）；D54（`MeasureActor` 延伸到撤銷與判定結案）；新 D55：型別化衍生與統一連帶撤銷（統一所有措施衍生關係的連帶撤銷）；新 D56：bank 條目存 `applicable_kinds`，比對依類別適用性過濾。D49、D50、D53 不變。

**子步驟**（每步 ≤ 3–4 模組；mutation 寫進 `mutation/b4-5.json`）：

| 步驟 | 範圍（模組） | mutation 驗收 |
|---|---|---|
| g1c-1 衍生、連帶撤銷、型別化撤銷者、自動化兩欄 | seller（schema、measure/revoke、model）、api seller proto、admin＋website 文案對映 | 拿掉衍生邊的遞迴 → 「原措施撤銷時衍生措施連帶撤銷」測試紅；連帶不撤銷衍生措施建立的認定 → 認定連帶測試紅；`revoked_cascade_from_measure_id` 寫成自己 → 測試紅；撤銷者 CHECK 放寬成兩者皆空 → 約束測試紅；`measures_linked_source` 拿掉 `derivation = 'LINKED_ACCOUNT'` → 「同一來源衍生兩筆同帳號重刊下架」測試紅；系統作者可寫 `automated_decision = NOT` → 約束測試紅 |
| g1c-2 contentmatch 擴充（只加不刪） | platform/contentmatch（`match_events`、`applicable_kinds`、`root_measure_id`）、catalog/evidence、social/evidence、app 接線（`app/contentmatch.go`、`app/module_events.go`、`app/media.go` 的指紋呼叫端） | `Candidates` 不依種類過濾 → 跨種類測試紅；撤銷措施後仍回候選 → 申覆成立測試紅；刪 bank 條目連帶刪 match event → 事件保留測試紅；衍生措施條目的 root 寫成自己 → 「命中衍生條目時 parent 是根」測試紅 |
| g1c-3 seller 待審與判定＋待辦切換 | seller（`match_reviews`、`AssessRepostInTx`、`ResolveMatchReview`、pub_review_items）、api admin seller proto＋httpapi、reviewqueue（改讀 seller pub）、contentmatch（forward migration 刪 `match_reviews`、`OpenReview`、pub） | 確認不追加認定 → 升級測試紅；放行不撤銷 X → 測試紅；逾期自動放行 → 測試紅；原措施撤銷不把 review 設 `VOIDED` → 測試紅；放行中間措施 X 時不重開「match event 命中 X 的 bank 條目」的措施 Y 的 review → 測試紅；reviewqueue 漏掉 seller 比對待審 → 待辦測試紅 |
| g1c-4 比對接線與擋公開 | catalog（`SetProductStatus`、改圖改標題）、social（發佈、改圖）、api 新 `ErrorReason` | 拿掉比對 → 重刊測試紅；OPEN 待審仍可上架／發佈 → 測試紅；先鎖商品再呼叫 seller → lockorder 檢查紅；高信心命中時請求的變更未寫入 → 測試紅；編輯改成先比對舊內容或證據快照取舊版 → 「編輯後以存好的內容比對並快照」測試紅；低信心路徑沒留下 review → 測試紅 |

g1c-3 碰 4 個模組（seller、httpapi、reviewqueue、contentmatch）是上限；待辦切換與刪舊 pub 在同一步，合併之間比對待審不會從待辦消失。若需再拆，只能把 contentmatch 的刪除拆成 g1c-3b，放在切換之後。

g2（admin 待審頁、客戶端呈現新 `ErrorReason`）照原計畫接在 g1c-4 後；`CASCADED` 的客戶端文案在 g1c-1 內一起改（契約變更同一次更新所有消費端），文案需 Will 同意。

## 決定（Will 2026-12-06，全照建議）

1. Q1：型別化衍生、單一 parent、指向根來源；`measures_linked_source` 限 `LINKED_ACCOUNT`；不另開 `match_event_id`。
2. Q2：`CASCADED` 統一取代原本兩個連帶撤銷原因，撤銷者型別化，改 proto 與三端；一律連帶是產品決定。
3. Q3：確認在自動措施上追加認定、放行以 `ADMIN_CORRECTION` 撤銷；比對依 `applicable_kinds` 過濾；`automated` 拆兩欄（內部，D35 觸發才對外）。
4. Q4：待審搬到 seller、contentmatch 存不可變 match 事件；放行中間措施 X 時重開命中 X 條目的 Y 的 review。
5. Q5：先呼叫 seller、再鎖自己重檢；高信心仍套請求的變更；編輯先存、以存好的內容比對與快照、再下架。
6. 子步驟 g1c-1～4。
7. （Will 2026-12-07，g1c-2 審查）bank 條目的 `applicable_kinds` ＝根措施主認定類別適用的種類 ∪ 條目自己的內容種類：D35 允許管理員引用不適用該內容種類的既有認定，只用類別會讓被下架的那種內容抓不到同種類重刊。
8. （Will 2026-12-07，g1c-3 開工簡報，全照建議）(a) 未確認高信心 `CONTENT_MATCH` 自動下架採 `basis = CONTRACT`（無 `lead_finding_id`、`derivation = CONTENT_MATCH`、`derived_from_measure_id = root`），`measure_requests_measure_basis_fkey` 加 `ON UPDATE CASCADE`；`AssessRepostInTx` 依 `account_id` 升序鎖相關帳號 stint 並鎖根措施／條目措施重檢 `ENFORCED`；賣家對自動下架有 `PENDING` 申覆時擋下 `ResolveMatchReview` 先走 `DecideAppeal`，已 `REJECTED` 時確認不得改 `statement`。(b) 確認時類別預設沿用來源主認定類別（不適用時須從 `policy.AppliesTo(content_kind)` 選定），嚴重度預設沿用來源升級前原始嚴重度再跑 `escalate()`；確認寫入管理員修訂、`automated_decision = PARTIALLY`、發 `MeasureRevised`。(c) 自動下架與低信心確認預設賣家理由為固定 `zh-TW` 模板；`ResolveMatchReviewRequest` 不帶 `request_id`（列鎖＋`etag` 冪等，修訂上文 Q1），`statement`／`note` 選填、必寫 `adminaudit`。
9. （Will 2026-12-07，g1c-4 開工治本重構，全照建議；推翻／修訂上文 Q4「不動 D38 可見性」、Q5「寫入請求內同步比對」與 D52「低信心 4xx 擋狀態轉換」）
   - **1A 統一可見性閘門**：賣家 `status`（`ACTIVE`／`PUBLISHED`）只表達賣家意圖；所有上架、發佈與編輯寫入請求都正常完成並回 200（`catalog` 不降回 `DRAFT`、`social` 不降回 `UNPUBLISHED`）。`seller` 新增唯讀發布函式 `pub_open_match_reviews()`，納入 `catalog` 的 `CatalogVisibilityPredicate`（`visible` 與 `viewable` 兩版）與 `social` 的 `ReadablePosts`（`jetgen pub`）。當內容**已經**有生效下架或 `OPEN` 比對待審時，再次呼叫明確上架／發佈／排程才擋回 `failed_precondition`＋`CONTENT_MATCH_REVIEW_PENDING`（4xx 零附帶寫入）。放行待審自動恢復可見；確認同交易關待審並建立下架措施。
   - **2A Transactional Outbox 非同步比對**：6 個公開與編輯入口（`catalog`：`SetProductStatus(ACTIVE)`、非草稿 `UpdateProduct` 改圖或改標題；`social`：`CreatePost(Publish=true)`、`PublishPost`、`UpdatePost(PUBLISHED)` 改圖或改內文、`RunScheduled`）在各自原本的單一交易內寫入並排入 River 篩選 job（`catalog` 補 `jobs.Enqueuer` 依賴）。背景 worker 讀最新內容（已刪或退回草稿／未發布則略過），取得圖片指紋與 `contentmatch.Candidates` 並以 `BestMatch` 計分，命中時開單一交易呼叫 `seller.AssessRepostInTx`（鎖序嚴格單向 `seller → catalog/social → contentmatch → preservation`）。
   - **3A 開待審當下凍結不可變證據快照**：`preservation` 新增 `HolderMatchReview`（`MATCH_REVIEW`）；`seller.match_reviews` 新增可空 `evidence_owner_kind`、`evidence_snapshot_id`，並將 `match_reviews_open_content` 升格為 `UNIQUE INDEX` 加上 `AssessRepostInTx` 鎖後重檢去重。低信心開啟待審時，由 `AssessRepostInTx` 發同步事件 `MatchReviewOpened`，`catalog`／`social` 訂閱者凍結當下不可變快照並將各圖 `pdq_hash`／`pdq_quality` 存入快照 JSON、掛上 `HolderMatchReview`。確認低信心待審時將該 `EvidenceRef` 帶入 `CreateContentMatchInTx` 路徑，`catalog`／`social` 的 `OnMeasureCreated` 驗快照歸屬、掛上 `HolderMeasure` 並從快照讀取文字與 PDQ 登記指紋（即使賣家已改圖或軟刪原內容仍成立）。放行、確認、連帶作廢（`VoidOpenMatchReviews`）與店家退場（`purge.retireBatch`）由 `seller` 發 `MatchReviewClosed`（供 `social` 清快取）並於最後釋放 `HolderMatchReview`。
   - **3A 修訂（Will 2026-12-07，B4-5g1c-4b 時拍板）**：證據改在評分當下凍結：篩選 worker 命中後先在擁有模組自己的交易凍結被計分的那份內容（含 PDQ），再呼叫 `AssessRepostInTx`（B4-7e 起與凍結在同一交易，`AssessActionNone` 時整筆回滾），以 `AssessRepostInput.EvidenceRef` 明確交出；`MatchReviewOpened` 訂閱者只驗快照歸屬並掛 `HolderMatchReview`。理由：開待審當下才讀現況，會在評分與開單之間被賣家編輯換掉，證據不是被計分的內容。原本的代價（`AssessRepostInTx` 不採取動作時留下未保全的快照，以 `UnheldGrace` 寬限）在 B4-7e 消除：同一交易回滾，沒有寬限。catalog 與 social 同樣適用。結案與撤銷後的重篩：catalog 在訂閱者鎖商品後比對；social 的訂閱者不鎖貼文、只排帶快照的 job 由 worker 比對，因為同一交易之後的事件可能鎖 catalog 的列，social 先鎖會倒轉全域鎖序（`TestProductionLifecycleEventsRespectLockOrder`）。
   - **子步驟重拆**：因每步不超過 3–4 模組，原 `g1c-4` 拆為 **g1c-4a**（`preservation`＋`seller` 可見性發布、待審證據保全與結案事件）、**g1c-4b**（`api`/`apperr` `CONTENT_MATCH_REVIEW_PENDING`＋`internal/arch`＋`catalog` 可見性閘門、非同步篩選與快照重用＋`app`）、**g1c-4c**（`social` 可見性閘門、非同步篩選與快照重用＋`app`＋`mutation/b4-5.json`）。

## 審查回覆

- 第 1 輪：B1、B2、S1–S6、N1、N2 皆核對程式後成立並已修正於上文；N1 的 39 是文中 rg 命令 2026-12-06 的實測結果。
- eBay 撤回時一併移除違規紀錄仍為〔記憶〕。
- 第 2 輪：B2 的前提不成立（訂閱者只 `FOR NO KEY UPDATE`、不改版本，`catalog/db/queries/products.sql:33-36`），已移除期望版本特例；其餘依 Will 決定修正。
