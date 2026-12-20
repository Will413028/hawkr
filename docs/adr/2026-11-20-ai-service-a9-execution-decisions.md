# ai-service 遷移 A9 的執行決定：記憶體輪次、每 run 一個 job、草稿加單次核准、邀請制詢價、修圖計數器配額

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-19 至 2026-11-25 分次決定） |
| 領域 | ai-agent |
| 日期 | 2026-11-20 |
| 影響範圍 | `backend/internal/modules/{assistant,procurement,imageai}`、`internal/platform/llm`、`api/hawkr/{assistant,procurement,imageai}`、website、admin、buyer-app、seller-app |
| 相關 | A9 計畫 D1–D5、D7 與實作期 D12、D14、D22、D24、D26–D29 在 `docs/adr/2026-11-19-ai-service-monolith-scope.md`（原決定、D5 修訂、E1–E10）；D35 在 `2026-11-23-seller-facing-hash-supersedes-snapshot-hash.md`；依賴表在 `2026-09-24-go-modular-monolith.md` 的 A9 修訂段。本檔不重複。行為規格在 `backend/docs/modules/{assistant,procurement,imageai}.md`，沿用盤點在三個模組的 `CARRYOVER.md` |
| 執行計畫 | A9 計畫與附件（已刪除，取回：`git show a5af6fb77:./backend/docs/plans/2026-11-19-a9-agent.md`，附件同目錄 `2026-11-19-a9-agent/`：`decision-brief.md` D1–D11 選項、`table-audit.md` S1–S11、`3b-3-inventory.md`、`3c-inventory.md`、`4-inventory.md` Q1–Q5、`domain-inventory.md` 缺陷 AD1–AD17、`spikes.md`、`residue.md`）；助理的舊行為 fixture 移到 `backend/internal/modules/assistant/testdata/legacy/` |

## 脈絡

ai-service（59 支 RPC、40 張表、約 37k 行）搬進三個模組，範圍與串流形狀已在範圍 ADR 決定。執行時要定的是：助理的輪次與限流、採購 31 張表從零設計後的形狀、run 帳本與中斷、詢價發布與報價、修圖的配額與大小、後台風格。約束：

- external：Vercel 外部 rewrite 上限 120 秒（文件未排除總時長，未實量）；ADK `session.Service` 沒有條件寫入（spike 讀碼）；ADK gemini model 曾於 v2.7.1 丟掉 `BlockReason`（v2.8.0 已修正；`imageai` 仍維持窄介面直打 `genai` client）；Java ordering 對 `acceptanceId`（BIGINT）冪等。
- inherited，仍成立：單體是單一進程（`backend/AGENTS.md`，部署未變）；外部 LLM 不在 transaction 內（單體規則 5）；只由契約值決定的文字放共用文案目錄（根 `AGENTS.md`）；後台寫入宣告權限並同 tx 稽核（`adminauth`）。
- inherited，不再成立：舊服務的預約表配額、`*_commands` 冪等表、確認快照與價格預覽、公開池 WISH_POOL、生鮮品相欄位、LLM narrator——都是農產時期或舊契約的形狀。
- 系統未上線，舊資料不搬、契約可直接改。

## 決定

| 計畫編號 | 決定 | 否決的方案與理由 |
|---|---|---|
| D6 | run crash 後標失敗、買家重送，不重驅（執行者後改為 E3 的 reconciler） | 重驅：LLM 不冪等，重跑結果不同且重複扣額度 |
| D8 | 候選的自由文字（`research_summary` 等）只給 LLM，不回買家；單一 DTO 以型別區分兩種受眾 | 消毒後都給：消毒規則無法證明完整，外洩邊界靠挑欄位 |
| D9 | 修圖與採購配額都是一列計數器＋條件 UPDATE，外部失敗退回；不建預約表 | 照搬預約表：預約只在跨進程長呼叫時需要，單一進程、呼叫在 tx 外用不到 |
| D10 | LLM provider 只搬 Gemini、DeepSeek；單一建構點 `platform/llm`，架構測試擋其他建構與 `generativelanguage.googleapis.com` 手寫 HTTP | 連 OpenRouter 免費模型：無 SLA，只用於實驗 |
| D11 | 農產命名在新 proto 一次改掉；relay 維持保留事件的 wire 形狀；ordering、catalog 經 `internal/legacy` client。單體沒有指標匯出，`ai_procurement_llm_*` 與 7 條 AI 告警規則刪除，A9 期間以 `llm.Model.Status()` 與 slog 呈現 | 等 B8 再搬：A9 被 ordering 卡住；保留告警規則：沒有資料來源的規則永遠不觸發 |
| D13 | 各 service 的 proto 與 handler 同一批推，不掛空殼、不放寬「契約中的 service 都已掛載」測試；助理 `tool_result` 只帶 tool enum 與成功與否，參數在 Go 測試裡比對 | 帶 `Struct` 參數：沒有 client 需求，只為 characterization 而擴大對外契約 |
| D15 | 助理：不存在或非本人的 `session_id` 回 NOT_FOUND（不自動建立）；以買家訊息語言回覆；tool 外包 panic recover 並每次呼叫都發 `tool_result`；未知 tool 由 Gemini `VALIDATED`＋`AllowedFunctionNames` 在解碼端擋；以「看到根 agent 最終回應」判 finished | 沿用自動建立 session：錯 ID 靜默開新對話；以 `ctx.Err()` 判定：取消與完成分不開 |
| D16 | `track_my_package` 查狀態 20、30、32、35、40、54，單筆失敗不略過；ADK data race 向上游開 issue（google/adk-go#2447、PR #2448），partial 結尾測試 `t.Skip` | fork ADK：只有 partial 結尾觸發，fork 的維護成本大於風險 |
| D17 | 空訊息回 INVALID_ARGUMENT；事件緩衝上限 4096、輪次結束保留 10 分；輪次逾時 2 分；失敗 reason `ASSISTANT_TURN_FAILED`；輪次不存在回 NOT_FOUND、游標超前回 `REPLAY_CURSOR_AHEAD`；冪等鍵（買家, `client_request_id`）隨輪次保留清除 | 空訊息給預設文字：伺服器替買家說話；游標過期另設 reason：與 NOT_FOUND 對 client 同一分支 |
| D18 | 每買家同時 2 輪、每分鐘 10 次（記憶體計數）；`GetLatestAssistantSession` 最近 100 則、以 400 事件為界、不分頁 | 不限：一位買家可佔滿 LLM 配額；分頁：助理畫面只顯示最近一段 |
| D19 | 採購 31 表從零設計（S1–S11）：一次搜尋一列、刪 lease 與 fencing；生效 revision 一種表示法，`answer_patches` 改具名欄位的 `turns`；JSON 改具名欄位；建立型方法冪等鍵放實體、其餘共用收據表，刪 4 張 `*_commands`；被參照列不可變、刪重複 hash 與快照欄；刪無寫入者的狀態值；建單重試用盡轉建單失敗並解 live 鎖；人工同義詞放模組資料檔、空表起步；候選只收 OPEN 店、不存店名；`BuyerDeleted` 刪買家資料、賣家可見紀錄匿名（`buyer_id` NULL） | 照搬：舊 schema 為重驅與公開池設計，每一項在新做法下都沒有讀者或寫者 |
| D20 | run 事件結束後保留 7 天，早於範圍回 `REPLAY_CURSOR_EXPIRED`；interrupt 不設到期；`BuyerDeleted` 先刪 `agent_runs`（CASCADE）再設 NULL；`WatchRun` 共用一條 LISTEN 連線扇出，每程序 500 條訂閱（推論值） | 每條 watch 一條連線（舊 AD11）：連線數隨訂閱線性成長；interrupt 到期：下一輪送出即取代，到期沒有讀者 |
| D21 | A9-3b 拆成帳本、run 方法、其餘方法三段；sweeper 標 `WORKER_LOST` 時退額度（逾時門檻已被 E3 取代） | 一段做完：計畫沒把 handler 與管線歸到任何一步 |
| D23 | 串流只留一個結尾事件 `finished`（失敗帶原因）；WAITING_FOR_INPUT 可直接取消不退額度、同對話新一輪自動取消舊的等待；CANCEL_REQUESTED 而 job 消失→CANCELLED；刪 EXPIRED 狀態 | 結尾分 `finished` 與 `error`：client 要處理兩種結尾的競態 |
| D25 | 連續選填計數與跳過欄位存 `turns` 具名欄位；縣市由 `platform/twaddr` 推導、台／臺正規化；`RejectedField.reason` 改 enum 經 ui-text；`ExactMatchRequired` 只有買家設定值被改才算更正 | 存 JSON：與 S3 衝突 |
| D30 | `ResumeRun` 同步檢查回答格式（INVALID_ARGUMENT，不加 reason），分類被拒時回答 run 以 `ANSWER_REJECTED` 失敗、中斷維持 PENDING；立即回 run_id，刪 `result`（reserved）；`OpenConfirmation.processing`；snapshot 只列目前需求最近 20 個 run | 同步等結果：回應時間取決於 LLM，與 E1 的送出 unary 不一致 |
| D31 | SubmitAnswer 同步、不建 run 不扣額度；Rewind 新增一版、不重新啟用舊版；ExecuteRfqPublication 不建 run；壞頁碼 INVALID_ARGUMENT；標題 40 字；刪除對話取消進行中 run、已刪除重送回成功；刪 `RFQ_ALREADY_AWARDED`；同店收藏覆蓋舊版 | 確定性指令也走 run：多一個 job 與串流只為套用已知答案 |
| D32、D33、D34 | 待答問題只由 `open_confirmation.question` 表示（刪 `item_disambiguation`）；SubmitAnswer 只收確定性回答，模糊文字導向 SubmitTurn；`turns.turn_result` 存第一次的回應，重送回放不重算（Stripe idempotency 做法）；`parent_revision_id` 是內容祖先，Rewind 的 parent 是倒回目標（git 分支語意）；無可倒回內容回 FAILED_PRECONDITION；`turns.command_slot` 記指令的欄位供重送比對 | 兩欄並存：同一中斷填兩處、有損重複；重送重算：planner 或文案變動後回應不同；從 JSON 推欄位：隨 wire 格式失效 |
| D36 | 賣家回價 hash 由 Go 重算（`rfqhash.SellerResponse`，`schema_version` "v1"、固定欄位順序、SHA-256），不含 ID、版本、時間與冪等鍵；列表與接受單同值 | 存 hash 欄：與 S5 被參照列不可變重複 |
| D44 | 刪公開池 WISH_POOL 與 `AudienceMode`，受眾只剩發布時凍結的直接邀請；賣家讀 publication 以 invite `store_id` 限定、查不到一律 NOT_FOUND；品相欄位換成選填 `spec_note`，hash 原像 v1 原地更新（上線後才凍結）；核准的候選集 NOT NULL、`ON DELETE RESTRICT` | 保留公開池：全站不篩選的公開池是業界避免的設計（SAP Ariba 邀請制；Alibaba Buying Request 依分類篩選並限額，憑記憶）；保留品相：生鮮時期欄位 |
| D45 | acceptance 加 `order_ref` IDENTITY 當 `CreateRfqOrder` 冪等鍵（ordering 搬入時刪）；Withdraw、Decline 不收 `client_request_id`；賣家寫入擋已婉拒、已有 ACTIVE 接受單、買家已刪、期限已過；發布預覽與 Execute 排除封鎖者與非營業店，回 `VERSION_CONFLICT(candidate_set)` 不透露封鎖；標 `ORDER_FAILED` 前用同一 `order_ref` 再呼叫一次（Java 冪等），命中既有訂單時核對買家與店家 | 以 UUID 當鍵：Java 欄位是 BIGINT；接受「回應遺失多一張訂單」：Java 已冪等，多呼叫一次即可消除 |
| D37、D42 | 修圖原圖 inline `bytes` ≤ 2 MiB（client 先縮圖），`ImageAiAppService` 讀取上限 3 MiB 容納 base64；規範 §十、§十一 加「只運算不保存的暫態圖片」例外 | presigned 上傳：圖片不保存，多一次往返與暫存物件；全域 2 MiB：契約的錯誤永遠發生不了 |
| D38 | 扣額度後程序 crash 不退回，接受為已知限制 | 修圖紀錄表＋River job 收尾：等於重建 D9 否決的預約表 |
| D39、D43 | 每用途 seed 一筆中性預設風格；預設由 `SetDefaultAiStyle`（AIP-136）設定，`default_style` OUTPUT_ONLY，同 tx 換預設並鎖該用途所有風格列、稽核一筆；刪除預設回 FAILED_PRECONDITION | 每筆旗標可寫：false 語意不明、併發撞唯一索引、取消舊預設漏稽核；用途上記指標：用途是 enum 不是資源，啟用約束降為程式檢查 |
| D40、D41 | 提示詞 ≤ 500 rune（共用伺服器文字計長）；配額 3 支先經 seller 確認店存在 | 不設上限：只靠 2 MiB 總量，提示詞可無限長 |

計畫內被後續取代的：D21 逾時門檻（→E3）、D20 R3 run 產出表（→E4 不寫產出）、D25(3) 兩層消歧（→E6）、D29(4) 候選集不存核准（→D35）、D39 的 `default_style=false`（→D43）。

## 理由

- 助理（D15–D18）沿用範圍 ADR E1、E2 的「單一進程用記憶體」取捨：上限、緩衝、冪等都在進程內，代價是多副本時要改共享儲存。
- 採購（D19–D34）的共同方向是「每個事實只有一個寫入者與一種表示法」：刪 lease、重複 hash、`*_commands`、兩欄並存的待答問題；代價是逐支 RPC 判定冪等與重送回放，用 `turn_result`、`command_slot` 兩欄換掉推導。
- 詢價（D44、D45）收斂成邀請制加可重驗的核准：賣家可見性只有一個依據；建單的冪等以 Java 現有的 BIGINT 鍵為準，ordering 搬入時再換。
- 修圖（D37–D43）以「不保存所以不走 presigned」「計數器而非預約」降低機制數，接受 crash 少 1 次額度。

## 結果

- A9-0 至 A9-7 完成（Will 2026-11-25）；PR #422、#442、#447、#451、#454、#456、#459、#460、#461、#477、#478、#479、#487、#488 合進 dev，dev `462ea3709` 起 integration、mutation 綠；`backend/services/ai-service` 不存在。
- 驗證指令：`rg "@ag-ui|agui_sse" --glob '!docs'` 為 0；`python3 scripts/check-migration-inventory.py` 通過。
- 觀察：characterization 以錄製 fixture 代替對舊 gateway 的 driver（Will 2026-11-25 接受，ai-service 已刪無法補跑）；修圖併發上限預設 21 未量測。

## Followup

收尾後的 pending（Will 2026-11-25：之後再改），主計畫 A9 段只留摘要：

- P1 D5 例外：assistant 的輪次在 serve 行程內以 goroutine 呼叫 LLM、imageai 在請求內同步呼叫（D38），都沒有 intent 列加 River job；補寫例外或改成 job。觸發：下次動兩模組的外部呼叫路徑，或上線前。
- P2 6 份 ai-service 時期 ADR 標 superseded：2026-08-22-agent-runtime-v6-divergence（已刪除，見 git 歷史）、2026-08-22-agent-runtime-delivery-decisions（已刪除，見 git 歷史）、`2026-09-13-procurement-category-fallback`、2026-09-18-ai-service-architecture-decisions（已刪除，見 git 歷史）（D1、D2→D9，D12→D27，D14→D10）、`2026-09-18-procurement-assistant-mvp-a-decisions`（D2、D3、D5）、2026-09-18-procurement-llm-extract-retry-and-timeout（已刪除，見 git 歷史）；逐項標。觸發：下次有人查這些 ADR，或上線前。
- P3 三份 `CARRYOVER.md` 補「公司時期未完成項」。觸發：同 P2。
- P4 沒參與實作的 agent 審整個 A9 的 diff。觸發：上線前。
- P5 Gemini、DeepSeek API key 放進單體 secret（Will）；`website/messages/en.json` `procurementAssistant` 的 14 條 en 文案待 Will 審；真 provider 冒煙由 Will 決定；website 與 App 各一個替身 LLM 撐 150 秒的重連測試；Vercel preview 實量 rewrite 是否限總時長（需 Will 授權部署）。觸發：上線前。

## 撤銷條件

- 單體改多副本：D17、D18 的記憶體緩衝與計數、D20 的每程序訂閱上限要改共享儲存。
- ordering 搬進單體：D45 的 `order_ref` 與再呼叫一次改為同 transaction 建單。
- Vercel 實量證實 rewrite 不限總時長：100 秒結束可放寬。
