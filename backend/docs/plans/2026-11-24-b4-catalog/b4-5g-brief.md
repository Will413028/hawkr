# B4-5g 重新上架偵測：決策簡報（v2）

狀態：定稿，Will 2026-12-04 全照建議（D47–D52）。v1（2026-12-04 早）以「catalog 內的比對＋待審表」為框架；Will 要求對照業界、治本，v2 重新從業界基線推導。拍板前不寫程式。

## 前提題：要改的程式是否排定要重寫或搬移？

否。catalog、seller 治理、`platform/preservation` 都已在單體、B4 剛建好；B4-6 只換 client 與刪 gateway 路由，不動這裡要碰的後端（讀 `2026-11-24-b4-catalog.md` B4-6 範圍）。沒有被後續步驟丟棄的重工。

## 業界基線（2026-12-04 網路查證，來源列在文末）

「防止被下架的內容回來」在業界是三層，缺一層就有繞道：

| 層 | 業界做法 | hawkr 現況（實測：讀 repo） |
|---|---|---|
| 1. 帳號累犯 | Amazon Account Health：同一政策 180 天內重複違規達上限即停權風險；eBay VeRO：重複侵權限制銷售或停權；Etsy、Walmart、Temu、TikTok Shop 都有 repeat infringer 條款 | **已有**：`seller.violations` 以帳號計，90 天內第 3 次 MEDIUM 升 HIGH（`backend/docs/modules/seller.md:114`，ADR `2026-10-18-seller-governance-consolidated.md:51`） |
| 2. 換帳號重來 | Tokopedia：保存被停權賣家的身分資料，新帳號身分相符即擋；Etsy 可拒絕終止後新開的店 | **已有**：KYC 身分雜湊 `account_identity_hashes` 與 `LinkedAccountHits`、終止事由 `LINKED_ACCOUNT`（`seller.md:134-138`） |
| 3. 同一內容重新刊登 | Meta Hasher-Matcher-Actioner（HMA，開源）：把已移除內容的雜湊放進「bank」，新內容上傳時比對，每個 bank 設定命中後的動作；圖片用 PDQ（Meta 開源的 256-bit 感知雜湊，附品質分數）；eBay：VeRO 下架的仿冒品不得重刊，未經 eBay 同意重刊可導致停權；Poshmark：反覆移除再重刊同樣商品本身是違規 | **缺**：這就是 B4-5g |

結論：B4-5g 的需求本身成立，但 v1 把它設計成「catalog 自己的偵測＋另一套待審狀態」，業界的形狀是**通用的雜湊庫（bank）＋比對＋動作**，命中的確認結果**回到既有的違規與措施流程**，讓第 1 層的累犯升級自動生效。v1 的 Q6「Art.23 計數延後」也錯了前提：累犯計數早就有，不需要新建，只要讓「確認重刊」成為一筆認定。

## DSA Art.23 的關係

Art.23(1)：對「經常提供明顯違法內容」的使用者，事先警告後暫停服務合理期間；判斷看一定期間內的件數、嚴重性與意圖，並寫入條款。它是第 1 層（帳號）義務，hawkr 的升級規則已是它的骨架；差的是「事先警告」與條款文字，依 D35 隨 DSA 延後（觸發：服務歐盟用戶）。B4-5g 只要保證重刊被確認時記成認定，Art.23 屆時不需要再改資料。

## 決定題

### Q1 架構：catalog 專屬比對，還是通用的雜湊庫
- 基線：HMA——平台層的 bank（已移除內容的指紋）、各內容來源送指紋比對、命中動作依 bank 設定。
- A 通用：`platform/contentmatch`（與 `platform/preservation` 同層），表 `contentmatch.bank_entries(content_kind, owner_scope, fingerprint_kind, fingerprint, measure_ref, active_until)`；擁有內容的模組在措施生效時（已訂閱 `MeasureCreated`，D37）登記指紋、撤銷時移除；在自己的寫入路徑呼叫比對。失敗條件：只有一種內容會用到時是多一層抽象。
- B catalog 專屬（v1）。失敗條件：social 貼文、評價圖片被下架後重貼時要再做一次，兩套門檻與動作。
- 限制帳：「只有商品先需要」＝自訂（範圍大小）；沒有實際限制擋 A。
- **建議 A**，本步接上 catalog（商品）與 social（貼文），兩者都已有措施訂閱與證據快照；review、im 不接（評價內容被下架後重寫的情境以既有帳號升級處理；私訊比對業界只用在 CSAM），觸發：營運回報同類重貼。可逆性：B→A 之後再抽要搬資料與改兩個模組；A→B 不會發生。
- 推翻條件：若 social 的下架量為零且無計畫，改為只接 catalog，但仍放在 platform 層。

### Q2 比對範圍（owner_scope）
- 基線：eBay、Amazon 以賣家帳號為單位；跨賣家比對（Brand Registry、Project Zero）依附權利人提交的資料。
- A 同一帳號＋KYC 關聯帳號。注意（實測文件、未追程式）：`LinkedAccountHits` 是措施詳情的即時讀取，身分快照會在措施結束時由 `Recompute` 刪除（`seller.md:106`），不能直接當比對範圍；做法是登記 bank 條目時把當下的帳號與關聯帳號 ID 存進條目；關聯帳號 ID 與 `measure_identities` 同生命週期（措施結束即刪），結束後的 180 天只比對原帳號，不多保留關聯推論。B 全平台。失敗條件：A 抓不到無關聯的新人頭；B 對共用官方圖片的合法經銷商大量誤判。
- 限制帳：B 缺權利人白名單與通報流程＝實際限制（資料不存在）。
- **建議 A**；B 的觸發：開放權利人（IP）通報時，bank 加 `owner_scope = GLOBAL` 的權利人條目即可，不改結構。

### Q3 指紋種類
- 基線：圖片 PDQ（業界標準、Meta 用於大規模比對，參考實作 BSD、附測試向量，建議門檻 Hamming ≤ 31、品質 < 50 不採用）；文字用正規化後相似度；大平台另加 embedding。
- A PDQ＋標題正規化 bigram 相似度。B dHash（v1）：實作更小但無品質分數、抗變形較差，非業界標準。C 加 embedding 模型：需外部模型與費用。
- 依賴（停止條件）：Go 沒有 Meta 官方實作，社群移植有 `haileyok/gopdq`（MIT）、`go-perceptual/pdq`（BSD-3、無 cgo）、`MatthewSH/pdq`，都未保證與參考實作位元一致。**建議手寫移植**（約 300 行，縮圖用既有 `github.com/cshum/vipsgen v1.3.11`），以參考實作的測試向量驗收（品質 ≥ 80 的圖與 C++ 結果距離 ≤ 10，參考 README 的準則）；**不新增依賴**。若你寧可用套件，我會先核對版本存在與發佈滿兩週再列給你。
- 文字：NFKC、小寫、去空白標點後的字元 bigram Jaccard，在 Go 算，不需 `pg_trgm`。
- **建議 A**；C 的觸發：審核資料顯示 PDQ 漏抓（裁切、翻轉、拼圖）成為主要繞道。門檻由 spike 校準。

### Q4 命中後的動作
- 基線：HMA 每個 bank 設動作；高信心比對自動處置（Meta 對已確認內容自動移除），模糊命中交人工；eBay 政策禁止 VeRO 仿冒品重刊並處分帳號（政策層面，未見公開的上傳當下自動攔截）。
- A 全部送審（v1）。B 全部自動下架。C 分兩級：高信心（PDQ 距離 ≤ 校準後的小門檻，且同一 owner_scope）→ 系統自動建立內容下架措施，引用原措施、標明自動化決定，賣家走既有申覆；低信心 → 進後台待辦，商品在待辦結案前不能上架。
- 失敗條件：A 人力隨量線性增加、明顯重刊也要等人；B 誤判直接處分合法賣家；C 若高信心門檻校準錯，自動處分誤判（以申覆救濟，且誤判率由 spike 量出）。
- 限制帳：v1 選 A 的理由是「上線前流量小、少一條路徑」＝自訂。
- **建議 C**。兩級的結果都落在既有措施，經人確認的重刊成為新認定（Q4b），所以第 1 層的累犯升級、申覆、證據快照、保存全部沿用，不新建待審商品狀態。
- 推翻條件：spike 量出高信心門檻下仍有誤判（樣本中不同商品落入門檻）→ 退回 A。

### Q4b 自動措施的執行者與依據（資料模型，Q4 選 C 才需要）
現況（實測）：`CreateMeasureInput` 要求正數 `AdminID`（`seller/internal/measure/create.go:92`、`model/measure.go:1189`），冪等鍵是 `(AdminID, RequestID)`（`create.go:368`）；違規依據只有兩種：新認定 `NewFinding`（類別、嚴重度、來源通報或來函）或引用既有認定 `CitedFindingIDs`（`model/measure.go:1165-1177`）；升級規則只數認定列。
- 執行者：
  - A1 系統執行者：沿用 `measure_revisions` 已有的系統作者模式（`system_cause`＋`measure_revisions_author_check`，`seller/db/schema.sql:590-597`），措施加 `system_cause = CONTENT_MATCH`；B3 下認定仍由管理員建立，`violations_admin_check` 不變，冪等鍵改為比對事件的 ID。失敗條件：門檻誤判時無人過目即處分。
  - A2 系統只產生草稿，管理員一鍵確認。失敗條件：等同全部送審，Q4 的 C 退化成 A。
- 依據：
  - B1 新認定：類別、嚴重度沿用原認定，來源新增「比對命中」（引用原措施）。計入升級；第 3 次可能在無人參與下升為 HIGH。失敗條件：門檻誤判直接累積點數。
  - B2 引用原認定：只下架、不新增認定，不計入升級。失敗條件：重刊本身沒有代價，第 1 層失效，違背業界「重刊即違規」（eBay、Poshmark）。
  - B3 自動下架引用原認定（B2），同時開後台待辦，管理員確認後才新增認定（B1）。下架即時、點數經人確認。
- 業界：Amazon Account Health 對自動偵測的違規也計次（FAQ 未區分來源）；DSA Art.20(6) 要求申覆不得完全自動決定。
- **建議 A1＋B3**：下架自動化（誤判以申覆救濟），點數需人確認，避免無人參與的升級。推翻條件：spike 量出高信心門檻零誤判且營運量大 → 改 B1。
- 自動化揭露：DSA Art.17(3)(c) 要求說明理由載明是否用自動化。**建議現在就在措施存 `automated` 欄**（資料模型一次到位，呈現隨 D35 觸發）。

### Q5 低信心命中的「上架前擋住」放哪（資料模型）
- 基線（未查證到具名平台的公開規格）：預先審核的平台用「審核中」狀態或擋上架的待辦。
- A 新商品狀態 `PENDING_REVIEW`（改 proto enum、CHECK、四端）。B `contentmatch` 的待審項目（`match_reviews`），catalog 的 `SetProductStatus` 與已上架商品改圖改標題時，有未結案項目就拒絕並回新 `ErrorReason`；`contentmatch.pub_review_items(at)` 接進 `reviewqueue`。
- 失敗條件：A 動到四端狀態機與可見性定義（D38 定案的單一條件）；B 賣家端只能從錯誤原因與讀取欄位知道在審核。
- B 的結案由 `contentmatch` 擁有（admin RPC 判定放行或確認，確認走 Q4b 的認定）；待審項目帶 `due_at`（建議 2 個工作天，自訂），`reviewqueue` 依期限排序；逾期不自動放行（自動放行會成為繞道），只在待辦頁標為逾期。失敗條件：無人處理時賣家無限期被擋——以期限與待辦逾期提示緩解。推翻條件：待審量使期限常態逾期 → 改為「先上架、事後審」（Meta 模式）。
- **建議 B**：與 B4-5c「措施期間只拒絕狀態轉換、不寫 status」（D7）同一模式，可見性定義不動。

### Q6 比對對象的有效期
- 基線：HMA bank 條目可設期限；eBay、Amazon 的禁止重刊對生效中的處分有效，處分撤銷即失效。
- **建議**：條目隨措施生效登記；申覆成立或撤銷時移除；措施正常到期後保留 180 天（對齊 Amazon 的 180 天違規窗口）；更長是自訂，沒有實際限制推離基線。

## 限制帳（推離基線的限制）

| 限制 | 類別 | 來源 |
|---|---|---|
| 跨賣家比對缺權利人資料 | 實際（資料不存在） | Q2 |
| DSA Art.23 警告與條款 | 實際（D35 延後，觸發：服務歐盟用戶） | D35 |
| 不新增依賴須經同意 | 實際（repo 規則） | `AGENTS.md` 依賴與供應鏈 |
| 只接 catalog、全部送審、dHash | 自訂（範圍、工作量） | v1，已不採用 |
| PDQ 手寫移植而非套件 | 自訂（避免未審核的社群依賴；代價是維護移植碼）。推翻：某社群移植通過參考測試向量且版本合規 | Q3 |

## 終點與觸發

終點：通用 bank＋PDQ＋文字＋（必要時）embedding，覆蓋所有可被下架的公開內容，權利人可提交全平台條目。本步做到 catalog＋social、帳號範圍、PDQ＋文字；其餘依上方觸發。

## 拍板後的子步驟草案

1. B4-5g0 spike：PDQ 手寫移植過參考測試向量；以樣本（原圖、縮放、重壓、裁 10%、浮水印、同背景不同商品）量距離分佈，定高低兩個門檻與誤判率。唯讀產出，不進產品碼。
2. B4-5g1 `platform/contentmatch`（只存指紋，不是第二套保全登記，證據仍走 D45；在 `platform/lockorder` 排定鎖序；`internal/arch` 的 pub 允許清單加 `contentmatch`；待辦種類若是 proto enum 屬對外契約，四端同一步改）：bank、比對、待審項目、`pub_review_items`；catalog 與 social 的登記與比對接線；高信心自動措施（依 Q4b）；新 `ErrorReason`。
3. B4-5g2 admin 待審頁與判定、website／App 呈現錯誤原因（文案經 Will 同意）。

驗收方向（mutation）：拿掉比對 → 重刊測試紅；撤銷措施仍比對 → 申覆成立測試紅；待審未結案仍可上架 → 測試紅；確認後不新增認定 → 升級測試紅；自動措施未標 `automated` → 測試紅；自動下架當下即新增認定 → B3 測試紅；逾期自動放行 → 測試紅。

## 來源

- Meta HMA／PDQ：<https://github.com/facebook/ThreatExchange/wiki>、<https://raw.githubusercontent.com/facebook/ThreatExchange/main/pdq/README.md>
- Amazon Account Health Rating FAQ：<https://sellercentral.amazon.com/gp/help/external/GR786P4BPEVKTBAG>
- eBay 被移除的刊登與 VeRO：<https://www.ebay.com/help/selling/listings/creating-managing-listings/removed-listings?id=4656>、<https://pages.ebay.com/vero>
- Tokopedia 等平台對 USTR 的陳述（2022）：<https://downloads.regulations.gov/USTR-2022-0010-0010/attachment_1.pdf>
- Poshmark 反覆移除重刊政策（二手整理）：<https://listperfectly.com/uncategorized/poshmark-excessive-listing-removal-policy-2025/>
- DSA Art.23：<https://www.springlex.eu/en/packages/dsa/dsa-regulation/article-23/>
- Go PDQ 社群移植：<https://pkg.go.dev/github.com/haileyok/gopdq>、<https://pkg.go.dev/github.com/go-perceptual/pdq>、<https://pkg.go.dev/github.com/MatthewSH/pdq>
