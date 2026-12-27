# seller 模組的沿用盤點 — 實作決定與差異

## 10e 第 5a 刀：賣家端 PayUni 狀態由伺服器推導（2026-10-21）

設計與決定：`git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller/step10e-5a-design.md`（v1.2）與它的「實作時的修訂」。`GetMyPayUni`、`PayUniRemedy` 的刪除與 `KYCFlow` 帶 `payuni` 見上面「階段 2（7c）」與 `PayUniProblemOf` 兩列。

| 沿用的機制 | 必要條件 | 今天是否成立 | 從零設計的做法 | 決定 |
|---|---|---|---|---|
| website 的 `payuniKindOf`／`payuniCopy` 與 seller-app 的對應碼：各自從 `bind_status`、`outcome`、`problem.remedy` 推導「PayUni 現在是什麼狀態、賣家要做什麼」 | 賣家端要顯示 PayUni 階段的說明與下一步 | 需求成立；兩端各寫一份推導不成立（前提 2026-10-15：可用性與原因由伺服器給，client 只呈現） | 伺服器給封閉的 enum 與說明句，client 只依值選版面 | 已改：`model.SellerPayUniOf` 一個判斷推導 `PayUniState`（八個值，每個值對賣家只有一種動作）、`explanation` 與可改欄位（`fix_fields`／`fix_store_fields` 依身分鎖過濾），階段只讀 `PayUniPhaseOf(reg)`；`CanResubmit` ⇔ 推導結果是 FIXABLE；兩個 client 與兩份文字表的推導碼全部刪除 |
| PayUni 拒絕只要不是商家層級終止就可重送，補救方式是聯絡客服也一樣 | 舊規則「被退回，或已核准且 PayUni 拒絕」可重送 | 不成立：賣家重送也改不了客服才能處理的原因（KYC ADR 文末修訂，Will 2026-10-21 F5 (a)） | 能不能自行重送與賣家被告知的動作是同一個判斷 | 已改：PayUni 拒絕而且補救方式是聯絡客服時是 CONTACT_SUPPORT，不能重送；`SaveKYCDraft`、`SubmitKYC` 不能做時回 `resubmit_unavailabilities`（九個 `KYCResubmitUnavailableReason`），`payuni.CheckResubmit` 在鎖內重查 |
| 綁定重試用完後 client 顯示「平台會協助重新送出」，實際沒有東西接手（`PayUniBindFailed` 事件沒有訂閱者） | 賣家被告知有人處理 | 不成立：文案承諾了沒有人執行的事 | 狀態本身就是待辦的來源，處理完（重新綁定）待辦自然消失，不需要訂閱者或已讀狀態 | 已移除：後台待辦種類 `PAYUNI_BIND_RETRY` 與重新綁定隨 PayUni 退場刪除（收款開通 ADR D14），seller 發布的待辦種類是 9 種；`PayUniBindFailed` 事件沒有訂閱者，PayUni 本體在後續單元整包刪除 |

## 10e 第 5b 刀：admin 對店家動作的可用性與原因（2026-10-21）

設計與決定：`git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller/step10e-5b-design.md`（v1.3）與它的「實作時的修訂」。

| 沿用的機制 | 必要條件 | 今天是否成立 | 從零設計的做法 | 決定 |
|---|---|---|---|---|
| admin 路徑對已關閉的店家回 `NotFound("店家已關閉")`（`stint.Lock`、`LockOpenAccountOf`、建立措施與終止的前置檢查） | 舊 seller-service「關店即軟刪除」：已關閉等於不存在 | 不成立：admin 讀得到已關閉的店家與它的歷史，資源存在而狀態不允許是 `failed_precondition`（錯誤模型 ADR） | `failed_precondition`，句子與可用性的原因同一個函式 | 已改：`CreateMeasure`、建立終止、重新綁定、核准、退回、重新查詢一律 `failed_precondition`；`LockOpenAccountOf` 沒有呼叫端，刪除；賣家端 `Authorize` 對已關閉回 `NotFound` 是賣家「目前的店家」的語意，不動 |
| client 從 `store.status` 推導哪些動作可用、為什麼不能（admin 的 `storeActions`、`reviewBlockedReason`、`canRebind`、`approveBlockedText`） | 沒有伺服器的可用性欄位 | 不成立：前提 2026-10-15「可用性與原因由伺服器給，client 只呈現」 | 伺服器給 `can_*` 與 `*_unavailabilities`，一張有效組合表 `storeActionRules` 同時是可用性與方法的前置檢查 | 已改，client 的推導碼全部刪除 |
| 商家認證審核不看店家狀態（退回與重新查詢在已關閉時仍可用；待辦 `review_kyc_application` 只看 `SUBMITTED`） | 員工要能處理任何一份審核中的申請 | 不成立：已關閉的店家沒有賣家可以回應，退回的通知沒有收件人，件卻永遠逾期留在待辦 | 審核佇列只放現在能裁定的件，主體停用時暫停，計時不算暫停的期間（同 PayUni 綁定的先例） | 已改：店家不是營運中（已關閉、等待刪除）或帳號停權時暫停審核；待辦、期限、商家清單「待審核」分頁與統計卡讀同一支函式；恢復營業與停權結束時自動回到待辦，期限從較晚的時間起算 |
| 重新綁定只檢查「綁定失敗、不是終止」，5a 在方法裡另加「註冊的申請不是已核准」 | 綁定 job 會把還沒審核的草稿送給 PayUni | 成立，但第二個條件寫在方法裡讓可用性與方法分成兩份 | 可用性與方法同一個函式 | 已改：`RebindUnavailableReasons` 的最後一個原因 `KYC_NOT_APPROVED`（沿用既有值，不新增 `KYC_RESUBMITTING`）；`ErrRebindApplicationNotApproved` 與舊 key 刪除；等待刪除也不能重新綁定（Will 2026-10-21） |
| delegation 把已關閉當成找不到（`Found=false`，9265） | 舊 seller-service 關店即軟刪除 | 不成立（同第一列） | 狀態如實表達：已關閉是 `Found=true`＋拒絕 `DenialStoreClosed`，舊碼只在 legacy 轉接層對應 | 已改，見 delegation 的 `CARRYOVER.md` |

## 10e 目錄 enum 文字守門（第 2、3 刀，2026-10-22）

設計與決定：`git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller/enum-text-guard-design.md`（v1.3）與它的「實作時的修訂」。

| 沿用的機制 | 必要條件 | 今天是否成立 | 從零設計的做法 | 決定 |
|---|---|---|---|---|
| 停權效果句寫在 client（seller-app `measure_display.dart` 以 `MeasureState` 選三句，L′ §7(d)「兩端資訊設計不同，留在 client」） | 兩端對停權的資訊設計不同，句子不共用 | 成立，但句子只在 `MeasureState` 的某個成員成立時才出現：那是這個值的說法，放在 client 就和目錄的名詞成為兩個來源，I-app-0 之後連 client 資源也放不了 | 只由契約值決定、而且兩個以上 client 用到，或只在某個目錄 enum 成員成立時才出現的句子進目錄（多語系 ADR D2 文末修訂） | 已改：`seller.Measure.suspension_active_until`、`suspension_active_open`、`suspension_ended` 進目錄（zh-TW 與 en）；website 的停權期間句不屬於這一類（終止合作提早 return 之後的補集），照 L′ §7(d) 留在 client |
| 守門依語法形狀（object key、`case`、Dart switch、map）列舉黑名單，已知三元式與 if 形式漏網，註記由 I-CI 補 | 擋下「目錄 enum 的文字有兩個來源」 | 不成立：形狀黑名單隔一種寫法就漏，而且 I-CI 的字面值 ratchet 不含 admin、也擋不到 I-app-0 之後的資源查詢 | 看條件：區域是否由受管 enum 的某個成員確定成立，區域裡有沒有使用者面文字 | 已改：規則 E 取代 D1／D2／R1／R2（兩個工具，含同檔與跨檔匯入的含漢字常數）；跨端檢查只比對對照表的形式（case、key、pair） |

## 改成一般電商：食品業者登錄與 FDA 轉報（2026-10-28）

ADR `2026-10-27-general-ecommerce-scope-cut` D3：食品業者登錄（`internal/foodreg`、`food_registrations`）與食安案件的轉報（`case_referrals`、`case_referral_replies`、`GetFDAExport`）直接刪除，不通用化。本檔原本與它們有關的列（登錄的狀態模型、事件、公開字號、2 年保存、轉報的冪等與回覆）一併移除；通報（含食安類別）、案件、處分、申訴與主管機關來函保留。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 食品業者登錄的審核資源與公開字號 | 平台賣食品（食安法第 8 條第 3 項） | 不成立：示範品類改成一般電商 | 受管制品類才有資格審核（Amazon gated categories） | 刪除：表、函式 `review_food_registration`、待辦種類 `FOOD_REGISTRATION`、同意紀錄的 `FOOD_REGISTRATION_NOTICE` 與 `food_registration_id`、admin 店家動作的兩個前置條件、清理的退場撤回與 2 年刪除（migration `seller_drop_food_registrations_and_referrals`） |
| 食安案件轉報主管機關（記錄、不轉報、回覆、追蹤日期、轉報資料匯出） | 食安法的轉報義務 | 不成立：只在平台賣食品時成立 | 同上 | 刪除：表、函式 `review_case_fda_referral`、待辦種類 `CASE_FDA_REFERRAL`、`cases_category_key` 與 `cases_decided_food_safety`；`review_item` 與 `pub_review_item` 少了 `food_registration_id` |
| 清理與來函保存共用店家列鎖 | 寫入保存條件的一方與清理要在同一組列上競爭 | 成立：參與者剩兩段清理（`RetireDueStores`）與來函的登記、完成、延長、申覆 | 鎖住之後再判斷 | 不變；`TestAuthorityOrderRegisteredAfterThePurgeShowsAlreadyPurged` 守住「來函登記先鎖帳號的店家列」 |

## A7-1c：內容下架措施的特例（2026-10-29）

A7-D7：社群內容（店家貼文、留言、討論區留言）的下架是店家的處分，要有理由、可以申覆（賣家條款 §18.4，SELF-IMPOSED 的產品承諾，保留），所以沿用 `measures` 當處分效果的唯一來源，種類 `CONTENT_TAKEDOWN`，不另開一套下架機制。它在 `measures` 裡有下列特例；每一項都因為內容下架不限制帳號：

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 措施的種類帶期間與限制效果（警告以外的種類有開始與結束、`Restrictive` 進停權期間與曝光） | 措施限制帳號的能力或曝光 | 對內容下架不成立：只讓指定內容不再公開，帳號與店家的曝光不變 | 平台對單則內容的處置（Meta、YouTube 的內容移除加申訴）與帳號停權分開記錄、分開生效 | 內容下架不算 `Restrictive`：不進 `effective_measures`、停權期間、身分快照與 `pub_exposable_stores`；`StateOf` 未撤銷時是 `ISSUED`（與警告同一個無限制狀態），列表的 `ISSUED` 篩選含它 |
| 措施有結束時間或預定生效 | 停權與預告終止要有期間 | 不成立：下架建立即生效，內容恢復只靠撤銷 | 下架到申覆成立為止，沒有自動到期 | `measures_takedown_check`：依據是認定、`starts_at = created_at`、沒有 `ends_at`；延長、縮短與結束的原因是專屬的 `CONTENT_TAKEDOWN_REVOKE_ONLY`（`MeasureActionUnavailableReason`；「沒有結束時間」與「依據違規認定」都不是這個種類的實情，要讓內容恢復只能撤銷或接受申覆，所以不沿用 `KIND_HAS_NO_END_TIME`、`VIOLATION_BASIS`） |
| 由 seller 發布下架與待審函式供內容模組 join（`pub_*`） | 內容的可見性取決於處分 | 不成立：下層模組往上讀 seller，social 另養複本與對帳 | 內容服務自己保存可見性狀態，由處分事件更新 | 步驟 11-1 刪除三個函式；撤銷措施重新打開待審時補發 `MatchReviewOpened`（`Reopened`），店家退場改成一店一交易 |
| 解除有申覆、補正（`REMEDIATION`）與結束（`End`）三條路 | 補正與結束只給 RISK 依據 | 內容下架只剩申覆：依據一定是認定，補正解除不適用；店家想換回內容可以自己刪掉再發合規的新貼文 | 內容移除通知的申覆（DSA 第 20 條的內部申訴）是唯一的救濟 | 結束的原因同上（`CONTENT_TAKEDOWN_REVOKE_ONLY`），補正請求本來就只收 RISK；接受申覆撤銷措施，由 `MeasureRevoked` 帶對象通知 social 還原；`RevokeMeasure` 只收手動原因，`CASCADED` 照舊被拒 |
| 措施的內容可以修訂（理由、結束時間） | 賣家看得到的理由會改 | 對象不成立：對象是「下架了什麼」的事實，改了等於改寫處分 | 內容移除的範圍改變要撤銷再重新通知 | `UpdateMeasure` 沒有對象欄位，`measure_contents` 只有建立時的寫入；要改就撤銷再建立（`TestUpdatingATakedownNeverChangesItsTargets`） |
| 措施的建立自己開 transaction、冪等靠先插入撞唯一鍵再重讀（作者分支的 partial unique 索引） | 單一 use case 自己的請求重送 | 對跨模組建立不成立：moderation 的處理與措施要同生共死，冪等由處理的狀態轉移擁有；重送的舊寫法在撞唯一鍵之後繼續下 SQL，違反單體規則 3 | 先鎖聚合再查冪等鍵，按作者使用對應 partial unique 索引作為 `ON CONFLICT` 目標；無 request_id 時不吞衝突 | `CreateInTx` 加入呼叫方的 transaction、不收 `request_id`、建立者是傳入的管理員；handler 路徑改成同一個 transaction 內先鎖目標帳號的 stint 再查 `(admin, request_id)`，插入落空（只剩目標在不同帳號的並行請求）回 `InvalidInput` 並回滾；關聯終止的唯一鍵改成鎖住後先檢查（`LinkedMeasureExists`），索引只是保底 |
| 認定的類別限於店家治理的 12 個值、來源只有 `finding_reports` | 認定指稱的是店家的行為 | 內容下架的認定指稱社群內容：類別含 `SPAM`、`HARASSMENT`、`HATE`，來源是 moderation 的檢舉 | 內部審核系統的違規分類與檢舉案件多對多 | `Assessable()` 是全部除了 `Other`，`violations` 與 `cases` 的 CHECK 跟著改；`ReporterSelectable()` 不含社群類別（`reports` 不變）；`finding_moderation_reports(violation_id, report_id)` 不加 FK（moderation 在別的 schema，單體規則 2 不建跨 schema FK；結構同 `finding_reports`，不合成一張帶 `source_kind` 的表，免得失去 `finding_reports` 對 `seller.reports` 的 FK）；升級規則只有一條累計，社群類別的 MEDIUM 照樣計入 |

## 8b：平台不收身分與銀行資料（收款開通 ADR D22、D37、D38）（2026-11-12）

收款開通 ADR D22、D36、D37、D38、D42、D45 與 8b 的「預設表」：KYC 只剩市集登記資料（公司名稱、統編、公司地址與電話、網站、商品類型）與公司補充文件，身分與銀行資料由 Stripe 持有。下列各列是被取代的機制的去向；上面各節對應的列已標註「8b 取代」，歷史描述不改。

| 被取代的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 身分證號、負責人身分證號、銀行代碼與帳號的欄位、AES-GCM 密文（AAD 綁申請與欄位）、遮蔽型別轉換、`KYC_ENCRYPTION_KEYS` | 平台自己做實名與收款帳號核對 | 不成立：實名與銀行帳號由 Stripe 驗證，平台不留這些資料（D22） | 資料最小化：不收就沒有外洩面 | 欄位、密文、遮蔽、加密金鑰與 `platform/seal` 的加解密刪除（migration `seller_payment_onboarding_schema`）；`TestKYCHasNoPersonalIdentityOrBankColumnsOrFields` 守「表與型別沒有這些欄位」 |
| 本名、英文姓名、生日、發證日期／類型／地點、銀行名稱的欄位與 `KYCField` 值 | 同上；本名也是後台佇列的列名與搜尋、憑證持有人比對的基準 | 不成立（D22、D37） | 同上 | 欄位刪除，proto 的欄位與 enum 值直接刪除，`v1alpha1` 不留 `reserved`（規則在 `docs/conventions/api-design-guidelines-connect.md`）；佇列的列名與搜尋改用店名（`KYCApplicationSummary.store_name`），公司名稱與統編照舊可搜；`MatchCertHolder` 只比對核准的公司名稱，個人賣家沒有基準（`HasReference = false`，交人工判斷） |
| `kyc_reveals` 加 `RevealKYCSensitive`、`ListKYCReveals`（限時授權、理由必填） | 看全文要有目的、限時、留痕 | 不成立：沒有全文可看；公司補充文件不是證件影像，有後台的 KYC 讀取權限就能讀（D36 選項 B） | 業界的 JIT 存取只用在機敏個資；一般營業文件用權限加讀取紀錄 | 兩支 RPC、授權表與 `RevealGrantTTL` 刪除；`GetKYCApplication` 直接帶補充文件的檢視網址與 `asset_id`；每次讀取先寫一列 `kyc_document_accesses`（誰、哪一張、何時，不掛授權，形狀同 `evidence_accesses`）才讀內容，寫不進去就不送（fail closed）；`TestKYCDocumentAccessIsRecordedBeforeTheBytesAreRead`、`TestKYCDocumentsNeedTheKYCReadPermissionAndEveryReadIsRecorded` |
| 證件位置（`slot`：身分證正反面、存摺、公司文件）與單張位置的合併邏輯 | 四種位置各一張，公司文件最多 10 張 | 不成立：只剩公司補充文件 | 同一種文件用一個有序清單 | `kyc_documents.slot` 刪除、主鍵 `(application_id, position)`；`KYCDocument` 帶欄位（`BUSINESS_COMPANY_DOCUMENTS`）與位置；檢視網址 `/documents/{position}` |
| 申請的 `*_hash` 與 `*_hash_key` 欄位、`kyc_identity_hashes`（申請的比對 hash 表） | 申請被個資清理時比對 hash 跟著清，防詐保存另存一份 | 不成立：只剩統編一種，申請上已有明文統編（D42） | 能直接比明文就不另存 hash | 表與欄位刪除；草稿「有沒有改」直接比明文統編；`LinkedAccountHits` 兩段併成一段都連 `account_identity_hashes`；金鑰環、換鑰重算（統編來源改成申請的明文欄位）與啟動檢查留著服務保存表 |
| 防詐保存的身分證號、負責人身分證號與平台自收銀行帳號三個種類（`account_identity_hashes`、`measure_identities`、`LinkedIdentity`、admin 的關聯類別） | 平台收了這些資料才算得出 hash | 不成立（D38） | 同上 | 三個種類的列與列舉值刪除（migration 先 DELETE 再縮 CHECK）；統編（`TAX_ID`）與 provider 回報的銀行 fingerprint（`BANK_FINGERPRINT`，進快照時是 `BANK_ACCOUNT`）不變；銀行帳號命中仍然只列出、不能建立關聯終止 |
| 申請的「銀行帳號與受處分帳號相同」標記（`shares_bank_account_with_sanctioned_account`） | 審核員看出共用帳戶 | 不成立：平台沒有銀行帳號可比（D45） | 銀行帳號以 provider 的 fingerprint 比對 | 欄位刪除；替代機制是 8d：待辦 `SHARED_BANK_ACCOUNT`（`review_shared_bank_account`，命中的定義與處分頁的關聯帳號共用 `measure_identity_hits`；處置存在 `measure_linked_reviews`，同步不寫入、不自動處分） |
| `IndividualKYC` 空 message | 個人與企業賣家互斥，型態由「設定了哪一支」表示 | 成立：個人賣家沒有專屬欄位後訊息變空，但 oneof 的分支仍是型態的唯一表示 | 空 message 作為 oneof 的旗標分支是 protobuf 的慣用寫法 | 保留空的 `IndividualKYC`（預設表）；`update_mask` 可以直接列 `individual` 或 `business` 這一支 |


## 10f-1：賣家端的詢問與檢舉清單（2026-11-22）

設計與決定：`git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller/step10f-1-design.md`（F1–F7）與 `step10f-3-design.md`（H1b）。「從零設計的做法」只寫程式與設計文件已經說出來的；設計文件沒有講的理由不補編。

| 沿用的機制 | 必要條件 | 今天是否成立 | 從零設計的做法 | 決定 |
|---|---|---|---|---|
| 附件轉正流程：`ReplyToInquiry` 先在 transaction 外預檢擁有者與狀態、再以賣家帳號為上傳者 `FinalizeEvidence`、最後在同一個 transaction 寫回覆與附件並排入引用同步（`inquiry_seller.go`，照 `measure/appeal.go`；F7） | 附件是機敏上傳的 staged token，轉正要在 transaction 外、而且不能替別人的詢問轉正 | 成立：不屬於呼叫帳號的詢問不轉正附件（`TestSellerCannotReadOrReplyToAnotherStoresInquiry`），轉正之後沒寫入的資產由 media GC 在建立滿 7 天後回收 | 同申覆附件的做法：預檢擁有者與狀態、轉正、transaction 內再判斷一次（鎖順序店家列、案件列、詢問列） | **B1 完成**：不在 transaction 外轉正：鎖住詢問列、確認可回覆之後，同一個 transaction 內 `Confirm`（`model.ConfirmEvidence`，上傳者是回覆的賣家帳號，不屬於這個帳號的 token 確認失敗、整筆回滾），寫回覆與附件列；附件從不 `MarkDeleted`（治理佐證寫入後不可改、不可刪）；沒有引用同步，與申覆共用 `model.ConfirmEvidence`，不另寫第二套 |
| 賣家端詢問以帳號為範圍，並豁免賣家能力與店家營運中的檢查（`httpapi/seller/declaration.go` 的 `exempt(inquiryReason)`；授權在模組的 `ownsInquiry`，F6） | 案件與詢問在店家關閉後仍在，開放中的詢問必須還能讀與回覆，案件結案時由系統撤回 | 成立：授權只看詢問所在店家的帳號等於呼叫帳號，不要求賣家角色或店家營運中；與措施、申覆（`appealReason`）同一種宣告 | 設計文件只寫「授權為帳號擁有該店」與「案件結案時自動撤回，不另加檢查」；以帳號而非以「目前的店」為範圍的理由與措施、申覆相同（程式註解） | 保留：各組各寫一句豁免理由，不整理成宣告表的通用類別（Will 2026-11-22） |
| 回覆者是互斥的兩欄：管理員代記的 `reply_recorded_by_admin_id`（管道 PHONE／EMAIL／MESSAGING／OTHER）與賣家的 `replied_by_account_id`（管道 SELLER_CENTER），由 `case_inquiries_reply_check` 保證二選一（`db/schema.sql`） | 回覆有兩種作者，各帶不同的欄位，且回覆與撤回互斥 | 成立：一筆詢問一則回覆（F3），回覆放在詢問列上，CHECK 直接保證全有或全無與二選一 | 設計文件只說明資料改動（加 `SELLER_CENTER` 管道與 `replied_by_account_id`、與管理員欄二選一）；schema 註解寫明：10f 改成多則回覆時才拆表（觸發：賣家要能補交），F3 已決定不做 | 保留兩欄加 CHECK，不改成「作者種類加作者 ID」（Will 2026-11-22） |
| `MyReportItem` 的共用欄位（`id`、`category`、`description`、`create_time`、`resolve_time`）對店家檢舉在線上出現兩次：一次在項目上，一次在 `subject.store`（`moderation.proto` `MyReportItem` 對 `report.proto` `StoreReport`）（A#5，接受的代價 H1b） | 一支清單要同時放社群與店家兩種檢舉，兩邊的結果型別不同 | 成立：兩套 `ReportOutcome` 的值不同（案件推導 vs. 每筆結果），選項 B（統一成一套新 enum）會丟掉區分或替社群硬造值 | H1b 選 A：共用欄位加 `oneof subject`，兩套結果各留在成員裡；代價是店家項目的共用欄位重複，由 `storeItemPB` 從同一個 `StoreReport` 複製（`TestListMyReportsStoreItemCarriesTheStoreReportAndSharedFields` 守住兩份一致） | 接受（H1b）；第三種檢舉加入時不預設重估（Will 2026-11-22） |
| 待回覆數 `pending_reply_count` 掛在 `ListMyInquiriesResponse`（`seller.proto`，帳號全部店家上 OPEN 的詢問數，不受篩選與分頁影響；A#6） | 導覽列徽章要一個由伺服器算的數字（F5），不能由 client 從分頁結果推 | 成立：client 只拿到一頁，數字必須與篩選、分頁無關；`TestSellerCanReplyAfterTheDeadlineAndAfterTheStoreClosed` 鎖住逾期與關店後仍計入 | 設計文件寫「待回覆數（可併入既有讀取）」，沒有另設計獨立的計數 RPC；合併在清單回應讓徽章與清單同一次讀取 | 保留：不另開獨立的計數讀取（Will 2026-11-22） |

## 收款與收入以帳號擁有的店家為主體（2026-12-25，ADR `2026-12-25-seller-earnings-single-posting-function` E11）

| 沿用的機制 | 必要條件 | 今天是否成立 | 決定 |
|---|---|---|---|
| 收款方法以現任店家為主體、宣告 `CAP_ACCOUNT_SELF_READ`／`CAP_PAYOUT_SETUP` | 只有營業中或關閉中的店需要收款 | 不成立：停權與已關閉的店一樣有款項與紀錄 | 請求帶 `store_id`，方法宣告豁免並自己驗擁有權，不看店家狀態；`CAP_PAYOUT_SETUP` 不再擋任何 API，連同契約值與能力矩陣刪除 |
| 已關閉店家專用的 4 支方法 | 已關閉的店沒有賣家角色，需要另一套入口 | 不成立：上一列的入口不看角色 | 已刪除 |
| 代行不能碰金流 | 代行 session 沒有金流能力 | 成立 | 不改：新方法一律不可代行 |

## Will 的決定（2026-10-01）與能力表的對照

- W-A：停權紀錄以 store_id 記來源，效果以帳號為單位；W-B：能力由生命週期與停權推導；W-C：等待刪除是 identity 的帳號狀態（accountdeletion ADR 的修訂）；W-D：地址存內政部鄉鎮市區代碼。帳號本人刪帳號時店家也是參與者，不必先關店。
- 經營類／履約類的分法與能力檢查 ADR 的對照，衝突時照 ADR：
  - `CAP_MARKETING` 含 dashboard 與報表（查看，按分法是履約類），ADR 停權時封鎖，歸經營類：等待刪除時也不能看 dashboard。
  - `CAP_ACCOUNT_CLOSE` 按分法是履約類、ADR 停權時白名單；但等待刪除的店家由刪帳流程關閉，自己關會讓申請卡住（審查 CR-F1），所以等待刪除時拿掉。這一項不是 ADR 的停權維度，與 ADR 不衝突。

## 與 seller-service 的差異

系統從未上線，schema 是新的 baseline，不搬資料。

- 表名 `seller.stores`（一列一個 stint），措施 `seller.measures` 以 `store_id` 記在店家上、效果以 `account_id` 為單位，另有 `seller.suspension_periods`；沒有 `is_current`、`city`、`district`、`postal_code`、`email`、`rating` 與 KYC、PayUni 的欄位。
- 生命週期是儲存的欄位，代碼是 UPPER_SNAKE；停權不存、讀取時由措施推導；新增 `PENDING_DELETION`（隨帳號刪除等待未結訂單）；停權的效果以帳號為單位，停權事件以停權期間為身分；能力由兩者推導。
- 地址存內政部鄉鎮市區代碼，不存縣市名稱與郵遞區號；logo、封面另存 asset ID（UUID），資產由 media 擁有，寫入的 transaction 內 `Confirm` 與 `MarkDeleted`。
- 開店先驗證全部輸入，建店、profile、授予 SELLER 同一個 transaction；店名必填、不產生隨機店名；不複製帳號的 email 與電話。
- profile 是部分更新，所有寫入者必帶版本；完成新手引導併進同一個更新。
- 停權狀態每次讀 DB 推導、fail-closed，措施到期不需要 job；停權的賣家可以關店、管理員可以刪除。
- 關店清掉 logo、封面並以 store_id 釋放引用；SELLER 在同一個 transaction 移除。
- 商家名單（7c 階段 4，8h-1 改寫）：`seller.prospects`（`prospect_id` IDENTITY、整列 `version`、UPPER_SNAKE 狀態、可為 NULL 的文字欄位、沒有 `public_*`、`match_*` 與 `media_version`、稽核欄是 `*_admin_id`）、`prospect_contacts`（聯絡方式清單：原值、可為 NULL 的比對鍵、每類型恰好一個主要的）、`prospect_distinct_pairs`（標記為不是同一家的配對）、`prospect_categories`；統編在進行中的業者之間由資料庫保證唯一，比對鍵不唯一：建立、改聯絡方式與還原撞到時回 `PROSPECT_MATCH_FOUND`，確認不是同一家才寫入並記下配對；合併併入聯絡方式、改掛配對與分類；疑似重複是尚未處理的配對（比對鍵或名稱相同），keyset 分頁；圖片併進 `UpdateProspect`，寫入的 transaction 內 `Confirm` 與 `MarkDeleted`；邀請子系統、`cmd/prospect-category-gen`、`seller_prospect_invites` 不搬。
- 事件在寫入的 transaction 內發出，只在停權期間真的開始或結束時發停權事件；沒有 outbox、Redis、會員方案。
- 治理：檢舉與食安通報合成一張 `reports`（通報人是登入的買家（2026-11-21 起沒有匿名入口與聯絡欄位），嚴重度由 admin 決定，去重以台北日為界）；違規（認定）與處分分開，處分是 `measures`（警告或停權，依據一到多筆認定或風險類型），停權不論依據都發停權事件；處分種類只有警告與停權；沒有公開違規列表、`seller_notification_log`、評分與 review 的 consumer；升級規則鎖店家列，不用 advisory lock；停權狀態讀取時推導，期間與事件由排在 `ends_at` 的 job 與只掃有進行中期間或此刻生效中停權措施的帳號的對帳維護；申訴的資格是帳號擁有措施，不看目前的店家。

## 特性測試

不採用雙跑的特性測試（遷移計畫 A3 決定第 11 項，比照 identity、buyer）：舊的一側要起 seller-service、gateway 與它們的資料庫，成本高；API 在步驟 8 重新設計後 REST 與 Connect 兩個 driver 對不上；而且盤點刻意修正的缺陷（先建店後驗證、整筆覆寫清掉電話、以 account_id 釋放圖片、停權的賣家不能關店）會讓兩側得到不同的結果。行為由本目錄與 `internal/closing` 的 integration 測試覆蓋，盤點的缺陷各有一個會在舊行為失敗的回歸測試；Connect handler 的測試在步驟 8。

## 架構審查步驟 11-2：處分表的讀寫離開留在 seller 的套件（2026-12-26）

- `restrictions` 原本的三個 `legacy_*` 欄位有實際讀者（`stint` 組出 `EffectiveMeasure` 的依據、終止事由與風險事由，賣家與舊理由的呈現讀它），改成一般欄位 `basis`、`termination_ground`、`risk_ground`，由寫入限制的呼叫端給值。
- 兩張關店原因表的 `measure_id` 生成欄只為外鍵存在，隨外鍵刪除；`source_id` 就是來源識別碼。
- `store_closure_reasons.released_at` 是新欄位。必要條件：關店原因是歷史列、終止要全部撤銷才能重開，而 `closing` 不再讀措施表，撤銷的事實只能記在原因列上。
- 終止生效與對帳 job、預告終止結束、作廢待審、延長證據保全與申覆保全由 `measure` 執行，以 `StoreClosed`、`StoreRetired`、`StoreOpened` 的指名訂閱觸發；`retain` 只剩來函的保全。

## 架構審查步驟 11-8b：店家快照（2026-12-27）

- 店家檢舉原本不凍結內容。快照沿用 `buyer`、`catalog` 的「呼叫端 transaction 內先鎖對象、再凍結」與共用的 `platform/evidence` 保存與清除：必要條件是檢舉後店家能改掉被檢舉的內容（ADR `docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`）。快照由 seller 擁有，不讓 moderation 讀 seller 的表。
