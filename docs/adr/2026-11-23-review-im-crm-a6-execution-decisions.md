# review、im、crm 遷移 A6 的執行決定：評分重算走 purge、client 整批切換、拿掉回覆引用、特性測試豁免

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-19 至 2026-11-23 分次決定） |
| 領域 | engagement |
| 日期 | 2026-11-23 |
| 影響範圍 | `backend/internal/modules/{review,im,crm,moderation,media}`、`api/hawkr/{review,chat,crm}`、website、admin、buyer-app、seller-app |
| 相關 | A6-D1–D9、D11、D14、D18、D21、D22、D23 W2、W5、W6 在 `2026-11-22-review-chat-crm-policy-in-monolith.md`；A6-D3、D5、D14 W6、D15–D17、D23 W1、W3、W4 在 `2026-11-22-im-realtime-delivery-connect-streaming.md`；A6-D19、D20 在 `2026-11-22-deactivated-identity-guard-at-owner.md`。本檔不重複。行為規格在 `backend/docs/modules/`，沿用盤點在三個模組的 `CARRYOVER.md` |
| 執行計畫 | A6 計畫與附件（已刪除，取回：`git show 79c5bfa41:./backend/docs/plans/2026-11-19-a6-review-im-crm.md`，附件同目錄 `2026-11-19-a6-review-im-crm/`：`decision-brief.md` D1–D8 選項、`domain-inventory.md` 缺陷 RD1–RD10、ID1–ID9、CD1–CD10 與 Q1–Q11、`interface-inventory.md`、`client-inventory.md`、各步驟設計書 `step-*-design.md` 的 W 題與審查對照） |

## 脈絡

review、im、crm 三個舊服務（34 支 RPC、7 張表、14 列事件、33 條 REST）搬進單體。政策、聊天通道、停用身分守門已各有 ADR；這份收其餘在執行中拍板的決定：提交評價的檢查順序、刪帳後評分怎麼重算、client 切換的批次、client 遷移浮現的契約題、收尾的重複碼與特性測試。約束：

- external：Java product-service 的 `ReviewStatsConsumer` 全量覆寫評分、不讀版本（`rg -i version` 無命中，2026-11-19）；Java 每次重發退款都換新 `event_id`（`RefundCompletedPayload.java:59`）；ordering、catalog 仍在 Java。
- inherited，仍成立：並行期單一生效者——舊服務在 gateway 後面處理流量直到刪路由（A6 不變量；A8 前 notification、Java 收到的事件形狀不變）；`platform` 不得 import 模組（單體規則）。
- inherited，不再成立：舊碼「先查訂單狀態再查擁有者」的順序、舊 App 以文字前綴拼回覆引用——都沒有契約依據。
- 系統未上線，舊資料不搬、契約可直接改。

## 決定

| 計畫編號 | 決定 | 否決的方案與理由 |
|---|---|---|
| D10 | 提交評價先檢查訂單擁有者，不是自己的訂單回 NotFound，再查狀態 | 照舊碼先查狀態：回 FAILED_PRECONDITION 等於向任何人透露該訂單存在與狀態 |
| D12、D13 | 刪帳後的評分重算只走 `review.purge_author` 每批同 tx 對該批 (店, 商品) 發的 `ReviewAggregateChanged`；刪除 `ReviewAuthorDeactivated` 與 relay 的逐組展開；purge 另加週期掃描補排失敗的 job | 刪帳當下發單一事件、relay 展開：purge 先跑完時 relay 列不到目標，Java 聚合停在舊值。兩條都留：延遲同級，只會每組重送。訂閱者 tx 內逐組發事件：無上限的工作搬進刪帳 transaction |
| RD8 | 評分聚合的競態接受到 catalog 搬遷：relay job 執行時讀當下狀態重算，全量覆寫的消費者收斂到最後狀態 | 事件加版本：Java 不讀，改 wire 形狀違反並行期不變量 |
| CD7 | crm ledger 冪等鍵：`order.completed` 取 `event_id`，退款取 `external_ref_id`（缺時 `case_no`）；每單淨額取 `GREATEST(…,0)` | 退款也用 `event_id`：Java 重發換新 ID，重複扣款 |
| 5b | `ReplyReview` 由評價所屬店推導，以不套公開述詞的 `review.ReviewStore` 取店：店主遇隱藏得 `REVIEW_HIDDEN`、遇回覆被下架得 `REVIEW_REPLY_TAKEN_DOWN`、遇作者已停用得 not_found，非店主遇不公開 not_found、公開 permission_denied（Will 2026-11-22；2026-12-12 修訂，見文末） | 用公開述詞取店：店主看不到自己被隱藏的評價為何不能回 |
| 4c | 下架的店家聊天訊息顯示墓碑；`REVIEW_REPLY` 下架只遮回覆，店家自己的視圖也遮；能回覆聊天（`CapChatRead`）就能檢舉，不另設權限；店家每日檢舉額度 20，與買家分開計數（Will 2026-11-21） | 另設檢舉權限：seller 沒有員工角色模型，權限沒有對象 |
| D24 | 聊天「回覆引用」先拿掉，要做時在契約加 `reply_to`；商品層級評價數與平均分由 review 新增統計方法（A6-5e），client 不分頁加總；評價列不提供封鎖，只留檢舉 | 保留文字前綴拼引用：契約外的格式，三端各自解析。client 加總：要讀全部評價、與公開述詞不一致 |
| D25 | website、buyer-app、seller-app 各自開 PR 跑 CI，但合併到整合分支 `a6-clients`，與 6e（接 relay、consumer、評分讀取換模組、刪路由）以單一 PR 進 dev；admin 與後端步驟照常進 dev | 各 client 完成即進 dev：資料分在單體與舊服務兩邊，提早接 crm consumer 與舊 crm-service 搶 queue |
| D26 | 契約造成的 UI 變動全部同意（CRM 拿掉搜尋、電話、Email、優惠券數，排序改依首購時間，載入更多；聊天拿掉附加按鈕）；website 補評價與聊天檢舉、封鎖入口；缺口補在 A6-5f（附圖筆數、店家版依買家取對話、文案目錄）；seller-app 未接畫面的回覆評價與全部已讀方法先刪 | 保留未接畫面的方法：沒有呼叫端的契約 |
| D27 | `mediaref` 的 7 份複本抽成泛型同步外殼（放 `media`，因 `platform` 不能 import 模組）；完成定義的特性測試在 A6 豁免 | 記成刻意重複：7 份只差型別。補特性測試：舊 REST 一側已刪，只會重複 integration 測試 |

預設（計畫列為沒有真正替代方案）：未讀數＝`seq > last_read_seq`，不維護計數；Connect 列表 keyset、不回總數；對話在首則訊息建立、CRM 客戶在首筆完成訂單建立；CRM 以 legacy consumer 保留 ledger 與投影，不改讀時聚合。接受的缺陷：ID8（圖片釋放經 media、GC 在 media）、CD4（入口只有名稱路徑，新 schema 用複合 FK）、CD10（tx 外呼叫 order，ordering 搬遷時消失）。

計畫內被後續取代的：D13 取代設計審查第 9 項的單一事件；D27 的泛型外殼 `media/sync_shell.go` 已隨 B1 刪除 `mediaref` 與引用同步而移除（B1 步驟 B1-9，取回：`git show 9298c8054:./backend/docs/plans/2026-11-21-b1-media.md`）。

## 理由

- D10、5b 同一原則：錯誤碼不替沒有權限的人回答資源是否存在。代價是店主與非店主的錯誤分支要各自測。
- D12、D13 選「工作跟著有上限的批次走」：每批發事件讓重算與刪除同 transaction，換掉跨 job 的時序假設；代價是同一組 (店, 商品) 可能多次重算，靠全量覆寫的收斂吸收。
- D25 以一個大 PR 換單一生效者：審查與衝突成本集中在整合分支，但 dev 上永遠只有一邊寫資料。
- D24、D26 接受使用者看得到的功能縮減（回覆引用、CRM 搜尋與聯絡欄位），換契約內只有一種表示法。

## 結果

- A6-0 至 A6-7a 完成（2026-11-23）；PR #407、#411、#412、#420、#421、#423、#425、#427、#428、#429、#430、#432、#436（`a6-clients` 含 #431、#433、#434、#435）、#443、#444 合進 dev；`backend/services/{review,im,crm}-service` 與 `pkg/blocklist`、`pkg/moderation` 不存在。
- 驗證：`ls backend/services | rg 'review|im-|crm'` 為 0；6e 以 backend-e2e-verify 擷取 `review.created`／`review.hidden`、`chat.message.sent` 的 wire 與 crm 入帳重送不重複。
- 觀察：Java order-service 在 e2e 以假服務代替，Java 端只對照程式碼；relay 端重連未測。

## Followup

延後項已搬回主計畫 A6 段（評分 `pub_*`、CRM 投影、先評後退款、im 進行中訂單精確查詢、notification 消費 review／im 事件、`reply_to`、seller-app 兩個畫面、`api/proto/review`），觸發條件在該段，本檔不重列。

- 兩支 App 的真機登入驗證（Will 2026-11-23 延後）。觸發：App 上線前的真機驗收。
- 串流經 web-host 反代與 Cloudflare 的實測（不緩衝、閒置超過 60 秒不被切）。觸發：上線前。

## 撤銷條件

- catalog 搬進單體：RD8 的接受與 relay 的評分重算改由 review 發布 `pub_*`。
- ordering 搬進單體：CD7 的退款冪等鍵與 CD10 的接受改為同 transaction 讀 ordering。
- 產品要恢復回覆引用：D24 加 `reply_to`。

## 修訂（2026-12-12，Will）

5b 原寫「店主遇隱藏得 `REVIEW_NOT_REPLYABLE`」，實作把評價被隱藏、作者已停用、店家回覆被下架三種原因都回這一個 reason，違反「一個 reason 一個原因」（`docs/adr/2026-12-12-rfq-write-closure-reasons-by-cause.md` 的原則，原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D89）。改為：

- 作者已停用：店主得 not_found（店家讀取本來就排除停用買家，評價列會被清除，不洩漏也沒有可處理的事）。
- 評價被平台隱藏：`REVIEW_HIDDEN`。
- 店家自己的回覆被措施下架：`REVIEW_REPLY_TAKEN_DOWN`。
- 判斷順序：作者已停用、隱藏、回覆下架；非店主的分支不變。`REVIEW_NOT_REPLYABLE` 從 `ErrorReason` 移除並 reserve。規則寫在 `backend/docs/modules/review.md`，`review.proto` 不再放說明。

不選：維持一個 reason（句子寫不成單一原因，店主分不出被處置還是作者離開）；三種各一個 reason（作者已停用的評價店家讀不到、即將清除，給 reason 等於揭露它）。業界基準：AIP-193 的 reason 指出直接原因；審核處置要告知被處置的一方（DSA 第 17 條，憑記憶未查證）。

