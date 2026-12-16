# media 遷移 B1 的執行決定：client 一次切換、特性測試對 Java 跑、Confirm 只在同一 transaction 冪等、代行上傳另立能力

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-21 至 2026-11-24 分次決定） |
| 領域 | catalog |
| 日期 | 2026-11-21 |
| 影響範圍 | `backend/internal/modules/media` 與七個擁有者模組（buyer、content、im、moderation、review、seller、social）、`api/hawkr/media`、delegation、`backend-characterization` CI、website、admin、兩支 App 的上傳 |
| 相關 | B1 計畫的其餘決定已在：D1、D3、D8、D9、D25 → `docs/adr/2026-10-03-media-references-owner-side.md` 文末兩次修訂；D2、D5、D17 → `2026-11-22-media-upload-channels.md`；D4、D17 → `2026-11-22-media-secure-stream-aead.md`；D7、D11 → `2026-11-22-media-cutover-without-legacy-path.md`（D7 的 2026-11-24 修訂寫在該檔文末）；D13 → `2026-11-22-media-public-image-reencode.md`。本檔不重複。行為規格在 `backend/docs/modules/media.md`，沿用盤點在 `backend/internal/modules/media/CARRYOVER.md` |
| 執行計畫 | B1 計畫與附件（已刪除，取回：`git show 9298c8054:./backend/docs/plans/2026-11-21-b1-media.md`，附件同目錄 `2026-11-21-b1-media/`：`interface-inventory.md` 缺陷 5.1–5.20、`upload-routing.md` 51 個上傳呼叫點與本機失敗流程、`test-map.md` 179 個 Java 測試去向與機敏上傳規格 U1–U16、`spike.md`、`lockorder-brief.md`、`media-append-only-design.md`） |

## 脈絡

Java media-service 改寫成單體的 media 模組，只管資產生命週期，不認識業務。上傳通道、加密、確認與刪除的介面已在上列 ADR 決定；執行時還要定：client 怎麼切、Java 特性測試怎麼跑、CI 用什麼物件儲存、代行營運怎麼上傳、`Confirm` 的重入語意、證據快照的圖片、與 dev 的 im 冪等衝突。約束：

- external：Java 的 R2 endpoint 寫死、沒有 path-style 開關，S3 替身接不上（`spike.md` (c)）；MinIO 社群版映像 2026-11-22 已不發佈（Docker Hub 404、quay 匿名 401）；repo 是 public，fork 的 PR 拿不到 CI secret。
- inherited，仍成立：主計畫階段 B 開工前條件「特性測試以 REST driver 對 Java 跑過」；根 `AGENTS.md`「上線前不受相容性約束」與「不留技術債」；delegation 的能力、稽核動作、資源是封閉集合並有 CHECK；`backend/AGENTS.md` 單體規則 4（鎖順序）與 5（外部呼叫不在 transaction 內）。
- inherited，不再成立：「B1 期間不改 Java media」只為了 Java 呼叫端還能上傳，B1-4 後它們已失敗（見 cutover ADR 修訂）。
- 系統未上線，開發資料可重建。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| client 切換（D6） | **A 單體端先落（B1-3），四個 client 同一步切完並刪 gateway 路由（B1-4）** | 單一合併單元很大（B1-4 與 B1-5 連做） | ✓ |
| | B 單體提供同路徑 REST 轉接，client 之後再換 | 留下會被刪的轉接層 | ✗ |
| 開工前條件「對 Java 跑過」（D10） | **A 新增 CI job：Postgres、Redis 用 `services:`，Java 以 `java -jar` 起，REST driver 對 Java、Connect driver 對單體跑同一份情境；服務清單參數化給 B2–B10 沿用** | 多一個 job（實測約 3.5 分）與維護 | ✓ |
| | B 不對 Java 跑，以測試對照表當規格 | Java 179 個測試全是 Mockito 單元測試，證明不了真實行為；要改主計畫的開工前條件 | ✗ |
| CI 的 Java 物件儲存（D12） | **A 不接儲存：Java 在 R2 設定不全時照常啟動，「建立會話」「完成」可測；機敏上傳與預覽的規格改以 Java 原始碼寫進 `test-map.md`** | 兩個端點只有文字規格，沒有對 Java 的特性測試 | ✓ |
| | B 改 Java 加 endpoint 與 path-style，起 S3 替身 | 為即將退場的服務改程式、加映像依賴 | ✗ |
| | C CI 用真的 R2 sandbox | CI 要放憑證，fork PR 拿不到；測試依賴外部服務 | ✗ |
| CI 與本機的 S3 替身（D15、D24） | **A Garage `dxflrs/garage:v2.5.0`（digest 釘住），CI 經 testcontainers、本機進 `docker-compose-infra.yml`** | Garage 不強制 `If-None-Match: *`，「只寫一次」只以 R2 實測為證（Will 2026-11-22 接受） | ✓ |
| | B SeaweedFS／CI 打 R2 sandbox／自己 build MinIO | 未評估相容性／要 CI 憑證／自維護映像 | ✗ |
| 代行營運上傳的能力（D16） | **A 新增能力 `media.upload` 與稽核動作；上傳者記管理員；上傳不寫代行稽核，稽核在擁有者確認時；不保留原始檔名** | delegation 的封閉集合與 CHECK 要改 | ✓ |
| | B 借用 `storefront.write` | 只有商品或貼文寫入權的管理員上傳不了；上傳本身不讓檔案生效，不該綁寫入能力 | ✗ |
| 代行的公開圖片（D21） | **A `MediaDelegatedService` 補 `BeginUpload`、`CompleteUpload`、`GetUpload`，website `/adm` BFF 轉發** | 多三支 RPC | ✓ |
| | B 代行公開圖片延後 | 代行換店面圖、商品圖不能用 | ✗ |
| `Confirm` 的重入範圍（D23） | **A 只在同一 transaction 內冪等；token 已在別的 transaction 確認過回 FailedPrecondition。擁有者以欄位前後差集決定 `MarkDeleted`，client 不重送未變的 token** | client 重送同一個 token 會失敗，擁有者要自己算差集 | ✓ |
| | B 跨 transaction 也回同一資產（原 D1 補充） | 一個資產可能被兩個擁有者共用，一方 `MarkDeleted` 弄壞另一方 | ✗ |
| | C media 記錄擁有者 | media 又認識業務 | ✗ |
| moderation 證據快照的圖片（D20） | **A 建快照時複製成 moderation 自己 `Confirm` 的新資產，只有快照期滿清除時 moderation 才 `MarkDeleted` 複本** | 每張證據圖多一份物件 | ✓ |
| | B media 加 hold API | media 認識業務 | ✗ |
| | C 接受證據圖隨擁有者換圖消失 | 申訴與稽核時證據不在 | ✗ |
| 賣家讀自己的 KYC 證件（D19） | **A seller 新增 `GET /api/files/seller/kyc/{document}`，店擁有者授權、經 `ReadSecure` 串流、`Cache-Control: private, no-store`；`download_uri` 指向它** | 多一個擁有者端點 | ✓ |
| | B 刪 `download_uri`，送件後不能再看 | 賣家補件時看不到已交文件 | ✗ |
| 公開圖片處理中與被拒（D18） | **A 沿用既有 loading 直到 `GetUpload` 回 READY；REJECTED 用各端既有錯誤提示顯示 `RejectReason` 文字（進共用文案目錄）** | 處理時間長時 loading 較久 | ✓ |
| | B 新增「處理中」狀態，逐端設計版面 | 版面與流程改動，需逐端同意 | ✗ |
| im.Send 的 request_id 冪等（D26） | **A transaction 開頭 `pg_advisory_xact_lock` 鎖 (buyer, store, sender, RequestID)，鎖到後先判重送，沒有才 `Confirm`；刪除重試迴圈，唯一鍵留作最後防線**；業界：Stripe idempotency key、IETF Idempotency-Key 草案（先佔鍵再做副作用） | 每次送訊息多一個 advisory lock | ✓ |
| | B 另建 idempotency key 表存回應 | messages 列本身就是回應，重複儲存 | ✗ |
| | C 轉成重試再重播 | 保留事後補救的重試迴圈 | ✗ |

## 決策

- 照上表各題的 A。
- 服務內部直傳（D14）：`PutPublic` 只收圖片，`PutSecure` 收 PDF 與圖片；直傳資產與上傳一樣建成暫存、回 staged token，擁有者以代為操作的使用者身分在自己的 transaction 內 `Confirm`，未確認的由 GC 回收。原本的消費者託運單 PDF 已隨物流商退場作廢（ADR `2026-11-15-fulfillment-seller-managed-shipping.md` 2026-11-24 修訂），port 留給之後有機敏直傳的模組。
- 依賴（Will 同意）：`aws-sdk-go-v2` v1.47.8 與 `service/s3` v1.114.9（憑證用 `aws.CredentialsProviderFunc`，不加 `config`、`credentials`）；`github.com/cshum/vipsgen` v1.3.11；Dart `packages/hawkr_api` 直接依賴 `crypto` 3.0.7 算 MD5（D22）；TS 算 MD5 用 `hash-wasm` 4.13.0，website CSP 因此加 `wasm-unsafe-eval`。
- 上傳流程只寫一份：TS 在 `@hawkr/api` 的 `connect/upload`，Dart 在 `packages/hawkr_api/upload.dart`。
- 公開物件 `Cache-Control: public, max-age=3600`（Will 2026-11-23）；有「刪除資產時清 CDN 快取」機制前不拉長。
- 測試對照表檢查腳本 `check-test-map.py` 不接 CI：它比對的 Java 測試已隨 Java media 刪除，沒有長期不變量。

## 理由

- D6、D16 的 A 都是「上線前不留之後要拆的東西」：轉接層會在下一步被拆，借用能力會造成授權錯配。
- D10 的取捨是「多一個 CI job」換「B2–B10 每個 Java 改寫都有可沿用的對 Java 特性測試」；B 把開工前條件降成文件比對。D12 接受兩個端點只有文字規格，因為它們在新契約裡本來就改形狀（機敏改分段、`secure_download` 刪除），對 Java 的特性測試能保住的行為有限。
- D23：跨 transaction 冪等看似對 client 友善，但 media 不知道擁有者是誰，無法區分「同一擁有者重送」與「兩個擁有者搶同一 token」；把差集責任放在擁有者，media 維持不認識業務。
- D20：保全是 moderation 的業務需求，由它自己持有複本，media 不加 hold 概念。
- D26：B1 讓 `Confirm` 進入 im 的 transaction 後，並行的同一 RequestID 的輸家會先撞到 token 已被確認（D23），原本「寫入時才發現衝突再重試」的順序因此錯誤；先佔鍵再做副作用是業界的冪等順序。

## 結果

- B1-1 到 B1-10 完成，PR #455、#467 合進 dev（2026-11-24）。對 Java 的特性測試 job `backend-characterization` 跑 11 個情境（run 44922753049、44923934360）；Garage 的簽章條件測試 run 45042169246；全部 `mutation/b1-*.json` run 45182692602 success。
- 驗證指令：`rg -l 'media_ref_sync|retired_assets|RefSyncer|legacy/mediaservice' backend/internal backend/cmd` 為 0；`backend/services/java/media-service` 不存在。
- 觀察：GC 與在途分段雙重失敗時可能留下密文孤兒物件（Will 2026-11-23 接受）；Garage 不強制 `If-None-Match: *`。

## Followup

- Java 服務的 21 條上傳流程（商品圖、出貨照片、售後佐證、確認收貨照片）與 invoice 的 2 條（稅籍證明、發票解鎖佐證，含其下載）本機失敗，到 B3、B4、B8、B9、B10 各自改寫時改用 `Confirm`；清單在 `upload-routing.md` 第三、四節（取回見上表）與主計畫 B1 段延後項。
- media 殘留清理（Java 呼叫端的 `MediaGrpcClient`、`java-proto` 的 `media.proto`、`api/proto/media`、`pkg/media`、CodeMeta `AssetReferenceType`）：觸發與主計畫 B1 段相同。
- R2 bucket 的 CORS 與 `tmp/` lifecycle、各環境的 `MEDIA_KEKS`：決定上線前由 Will 設定，並把 bucket 規則放進版控。

## 撤銷條件

- 系統要在 B3–B10 改寫前上線或給外部試用：本機失敗的上傳流程不能接受，見 cutover ADR 撤銷條件。
- 出現第二個在擁有者 transaction 內被同步呼叫寫入的模組：比照 media 只新增列（`2026-10-03` 修訂），重新評估 D23 的重入範圍是否通用。
