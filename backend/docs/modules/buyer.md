# buyer 模組行為規格

本文是單體 `buyer` 模組行為的唯一來源。買家業務身分與個人資料的擁有者。

## 1. 範圍與公開面

- 買家 stint、profile、頭像、收貨地址、收藏、追蹤（賣家訂閱）、個人封鎖、瀏覽與刪除。補貨訂閱在 catalog（`backend/docs/modules/catalog.md` §7）。stint 換新一律插入新列、不在同列重發（ADR `docs/adr/2026-07-11-identity-store-stint-symmetry.md`）。
- 額度週期與預設額度（設計書 59、ADR `2026-09-18-buyer-membership-entitlement-model`）。
- 業務事件在同一個 transaction 內發布（含進入刪除中時的 `BuyerDeletionRequested`、關閉時的 `BuyerDeleted`、放行清除時的 `BuyerErasable`）；River 清除個資與釋放頭像。
- 買家不是 identity 的角色：建立與關閉買家都不授予、移除角色，也不自己鎖帳號。
- buyer_id、address_id 是資料庫發號的 IDENTITY 整數；membership 是 UUIDv7；收藏、追蹤等關聯用複合自然鍵；商品與 SKU 在 catalog，ID 是 UUIDv7（`favorites`、`visit_history`、的 `product_id`，不建跨 schema FK）（ADR `2026-09-25-row-identity-by-data-kind`）。
- HTTP 路由屬於 httpapi。legacy gRPC（`internal/legacy/buyerserver`）在 `internal/legacy`，服務還沒搬進單體的舊服務經它們呼叫 buyer。

## 2. 買家的建立與生命週期

- 帳號活著 ⇔ 買家活著（ADR `2026-09-30-account-created-provisions-buyer`）。買家只在 identity 建帳的 transaction 內由 `OnAccountCreated` 建立；一個帳號一生只有一個買家（DB `UNIQUE (account_id)`）。重送，或買家關閉後再建，都回錯誤讓建帳回滾，不重讀、不補建。
- 買家的顯示名稱取 identity 帶來的 provider 姓名（去頭尾空白）；為空則用 `Hawkr 用戶` 加四位隨機數字，超過 100 字元截斷，所以不會是空的。
- 買家只由 `offboarding` 隨帳號刪除關閉；本模組不訂閱 `AccountDeleted`，沒有第二條關閉路徑。存活帳號查不到現任買家是不變量被破壞，呼叫方回 internal。
- 狀態有 ACTIVE、PENDING_DELETION、CLOSED。CLOSED 必有 `deleted_at`；`erasable_at` 只能在 CLOSED 上，PII 只能清有 `erasable_at` 的列。
- `BeginDeletion` 把買家從 ACTIVE 轉成 PENDING_DELETION，並在同一個 transaction 發布 `BuyerDeletionRequested` 一次；重送不重複寫入，之後的關閉不再發。訂閱者只該排入自己的清除 job。刪帳申請不能撤回，只有完成。
- `CloseForDeletion` 可關閉 ACTIVE 或 PENDING_DELETION，重送安全。關閉只做停用與對外隱藏：同一個 transaction 逐筆發 `FavoriteRemoved`（收藏列不刪，商品的收藏數立即正確）、發布 `BuyerDeleted`；地址、收藏、追蹤、封鎖、瀏覽與個資都留到放行清除；頭像在同一個 transaction 換成加密副本留著，公開檔標記刪除，舊網址失效。已關閉的買家不列入追蹤者清單、追蹤數與統計，也不列在別人的買家封鎖清單。守門：`TestDeletionLifecycle`、`TestClosedBuyersStopCountingAsFollowers`。
- 放行清除：訂閱 `identity.AccountErasable`，在同一個 transaction 鎖該帳號的買家列、寫 `erasable_at`、發 `BuyerErasable`（買家 ID、帳號 ID、時間）並排 `buyer.erase` job；買家沒有關閉時回錯誤，重送不重寫、不重發。鎖順序：identity 帳號列（發布端持有）、買家列。守門：`TestReleaseRecordsAndPublishesBuyerErasableOnce`、`TestReleaseRejectsAnOpenBuyer`。
- `buyer.erase` 只清 `erasable_at` 有值且 `pii_cleared_at` 為空的買家：鎖買家列後先查本人帳號的依法保留（保留中整筆不清，`pii_cleared_at` 留空），再刪地址、收藏（不再發事件）、追蹤、兩種封鎖（含以他為對象的 `blocked_buyers` 列，封鎖者帳號被保留的除外）、瀏覽，頭像記成退場，清沒有保全的證據快照，清 `buyers` 列的個資。
- 前置條件：`BeginDeletion` 與 `CloseForDeletion` 只由 `offboarding` 在已以 `identity.LockAccount` 鎖住帳號列的 transaction 內呼叫。鎖順序是帳號列先於買家列；本模組只鎖買家列。刪帳時買家一定關閉。買家列的鎖分兩級：業務寫入（`stint.Require`，`LockBuyer`）是 `FOR NO KEY UPDATE`，與其他模組守門的 `FOR KEY SHARE` 不互斥（業務寫入不改 `buyer_id`、`account_id`）；狀態轉換與刪帳（`BeginDeletion`、`CloseForDeletion`、`LockForDeletion`，`LockBuyerForTransition`）是 `FOR UPDATE`，等守門的 transaction 提交（`TestOwnerGuardDoesNotBlockBusinessWritesOnTheSameBuyer`）。
- 刪帳由 `offboarding` 編排（seller 也是參與者）；buyer 只提供 `BeginDeletion` 與 `CloseForDeletion`，不刪帳號。
- `LockActive(ctx, buyerID)` 給其他模組的寫入路徑，在自己的 transaction 內以 `FOR KEY SHARE` 確認買家是 ACTIVE，鎖持有到 transaction 結束。`BeginDeletion` 的排他鎖要等它：申請刪除之前成立的寫入一定先於清除 job 提交；之後才開始的回 FailedPrecondition；已關閉回 NotFound；沒有 transaction 時回錯誤。鎖順序是帳號列、買家列、呼叫方自己的表。
- pending 期間只禁止新增收藏與追蹤；profile、頭像、地址、瀏覽與會員仍可寫。
- 清除補跑：`buyer.cleanup_pii` 在啟動時排程並每小時補跑，以 `ByPeriod = time.Hour` 去重；以買家 ID 游標掃 `erasable_at` 有值而未清的列，一位一個 transaction，一位失敗不擋其他。沒有另外的等待期。未清 PII 的暱稱必須 1–100 字元，清理後為 NULL。守門：`TestOnlyReleasedBuyersAreSwept`。

## 3. 個人資料與頭像

- 更新以 SQL 條件式版本比對；profile 與地址各自持有版本。
- profile 在買家列鎖內合併：nil 保留，`DisplayName` 空字串拒絕，Phone、Gender、City、Job 空字串與 BirthDate 零值清為 NULL。並行的 profile 更新不遺失任何欄位。
- gender、買家與會員狀態、會員 source 有 CHECK；寫入驗證與受限轉移由純函式驗證涵蓋。會員 source 的唯一儲存值是 ADMIN，SYSTEM_DEFAULT 只在記憶體合成權益。
- 換頭像在版本條件的 transaction 內：通過版本與合併後的文字驗證後 `Confirm` 新資產（必須是公開圖片），寫 object key 與 asset ID（UUID，`buyers_avatar_asset_check` 要求成對），並把被換掉的資產 `MarkDeleted`。任何一步失敗整筆回滾，新資產仍是暫存，由 media 的 GC 回收。
- 關閉買家時以 `CopyToSecure` 留下加密副本、把 `avatar_asset_id` 換成副本，並 `MarkDeleted` 公開的頭像；放行清除時再刪副本。沒有頭像不動任何資產，重送冪等。
- 實體刪除由 media 的 job 做，買家不排 job、不保存引用或退場名單。
- 檢舉快照以案件 ID 作 `capture_id`，在檢舉 transaction 凍結顯示名稱與頭像，並與第一個 `REPORT_CASE` hold 原子提交。頭像複製至 SECURE 後由快照擁有。`pii_cleared_at` 清理跳過有 active preservation hold 的快照；沒有 active hold 時，cleanup 在同一 transaction 刪快照並呼叫 `MarkDeleted` 標記副本。

## 4. 收貨地址

- 每個買家最多一個 default 地址（DB partial UNIQUE）。寫入先鎖買家：新增首筆自動成為預設，修改保留原預設，刪除預設後按 `updated_at`、`address_id` 遞補。
- 公開 Go API `DefaultAddress(ctx, buyerID) (Address, bool, error)` 給 cart 預覽運費：沒有預設地址回 `false`，不是錯誤；在呼叫方的 transaction 內讀取，不鎖買家（`TestDefaultAddressFollowsTheDefaultFlag`）。
- 預設地址切換會遞增受影響地址的版本。清單用 keyset 分頁。
- 每個買家的地址數以 `model.MaxAddresses`（20）為上限：新增時在買家列鎖內計數，超過回 FailedPrecondition（要先刪掉一筆，〈API 設計規範（Connect）〉§八）。地址清單的預設頁大小等於上限，一頁就是完整清單。
- 收貨地址（`Address.postal_address`）是國際地址結構 `hawkr.common.v1alpha1.PostalAddress`：`region_code`（ISO 3166-1 alpha-2 大寫，必填，必須是 `postaladdr.EnabledRegions()`，現在只有 `TW`）、`postal_code`、`administrative_area`、`locality`、`address_lines`（1 到 2 行，每行 1 到 255 字，至少 1 行）（ADR `2026-12-16-international-postal-address-model`）。寫入前由 `platform/postaladdr` 的 `Normalize(…, ForShipping(), "address.postal_address")` 驗證並正規化，違規回 `invalid_argument`，欄位路徑是 `address.postal_address.<欄位>`（行是 `address_lines[i]`）。`ListAddresses` 的 `enabled_region_codes` 是新地址的可選國家（`postaladdr.EnabledRegions()`），每頁都帶，client 不另寫清單；既有地址的國家不在清單內時 client 保留原值。
- `TW`：`administrative_area` 是 twaddr 的縣市 5 碼、`locality` 是鄉鎮市區 8 碼（前 5 碼須等於 `administrative_area`），兩者必填；請求的 `postal_code` 忽略，由伺服器依 `locality` 推導 3 碼並回傳。其他國家（開放後）：`postal_code` 最多 16 字、`administrative_area` 與 `locality` 最多 100 字，文字，選填。
- website 的地址表單依所選國家切換欄位。
- `update_mask` 列 `postal_address` 時整個換成請求的地址（不能只改其中一欄）；不論是新增或修改，缺 `postal_address` 回 `invalid_argument`。
- 儲存在 `shipping_addresses` 的 `region_code`、`postal_code`、`administrative_area`、`locality`、`address_line1`、`address_line2`，DB 的 CHECK 守住國家碼格式、`TW` 的代碼形狀與前綴一致、行長度與「第二行必須有第一行」。

## 5. 收藏與追蹤

- 收藏與瀏覽清單的商品卡片 `availability` 取 catalog 的供貨狀態（D70），不另加規則；買家看不到的商品（`visible` 為假）不帶 `availability`。
- 收藏與追蹤是複合鍵。事件只在真正插入或刪除時發布，重送不重複發。pending 的買家不可新增。
- 追蹤的粉絲清單由模組提供 keyset `Subscribers` 與 `SubscriberCounts`。
- 粉絲統計 `SubscriberStats(storeID, windows)` 一句查詢回總數與每個時間窗 [start, end) 的新增追蹤數：1 到 4 個窗，同一個 snapshot。期間的界線由呼叫者決定，百分比由呈現層計算。

## 6. 個人封鎖

- 兩張表。`blocked_buyers`：買家封鎖買家，主鍵 (blocker_buyer_id, blocked_buyer_id)，兩邊都 `REFERENCES buyers`，CHECK 不能封鎖自己，反向索引 (blocked_buyer_id, blocker_buyer_id)。`blocked_stores`：買家封鎖店，主鍵 (blocker_buyer_id, store_id)，`store_id` 在 seller、不建跨模組外鍵，反向索引 (store_id, blocker_buyer_id)。兩種對象是兩個號碼空間。
- API 兩組：`BlockBuyer`／`UnblockBuyer`、`BlockStore`／`UnblockStore`，冪等，回「有沒有改變」，不發布事件。封鎖要發起者營運中，解除不用。封鎖買家檢查對象存在且沒關閉，封鎖自己回 InvalidInput。店是否存在 buyer 不檢查，不依賴 seller。
- `ListBlockedBuyers`／`ListBlockedStores` 用 keyset，新的在前。`IsBlockingStore` 回買家是否封鎖店；`IsBlockedBetween` 回兩位買家任一方向是否封鎖。social 的查詢 join `pub_blocked_stores()`、`pub_blocked_buyers()`。
- 買家個資放行清除時（`buyer.erase` job，`internal/deletion`）同 transaction 刪他發起的兩種封鎖與以他為對象的 `blocked_buyers` 列；封鎖者帳號有未到期保留的那一列留著，補清時重試。各店對他的封鎖在 seller（seller 自己清）。以店為對象的列在店退場後保留。
- 封鎖買家在同一個 transaction 依 buyer_id 升冪鎖兩列（發起者 `LockBuyer`、對象 `LockBuyerShared`），鎖到後才檢查狀態：與對象刪帳並發不會留下指向已關閉買家的列，兩人同時互相封鎖不會互等。封鎖店只鎖發起者。

## 6a. 買家限制

ADR `docs/adr/2026-12-27-buyer-enforcement-as-measures.md`。限制帳號的買家身分，店家身分不受影響；停權整個帳號是 identity 的事。

- `buyer.restrictions` 每筆措施一列（主鍵是措施 ID）：買家、成立時間、`ends_at`（空值是直到解除）、解除時間。理由與類別在 moderation。受限是「任一列未解除且 `ends_at` 晚於呼叫方時間」，到期不靠任何工作（`TestARestrictionHoldsUntilItIsLiftedOrItsEndPasses`）。
- `RestrictBuyer`、`RescheduleRestriction`、`LiftRestriction` 只有 `moderation` 能呼叫（`internal/arch` 的 `TestBuyerRestrictionEntriesAreOnlyCalledByModeration`）。三者先以 `FOR UPDATE` 鎖買家列（與 `LockActive`、`LockNotClosed` 序列化）；刪除中的買家照常受理，已關閉的不能新增或改期、仍可解除。
- buyer 不發限制事件；通知由 moderation 的買家措施事件負責。
- 買家關閉時全部未解除的列一併解除。清除個資不動限制列（`TestRestrictionInputsAndBuyerStates`）。
- 受限與否每個請求直接讀資料表：`RequireUnrestricted`（買家 ID）、`RequireAccountUnrestricted`（帳號 ID）、`AccountRestricted`（帳號 ID，只回是否受限），Require 受限回 `PERMISSION_DENIED` 與 `BUYER_RESTRICTED`。
- 入口：`internal/httpapi/buyer_restrictions.go` 把每個 App 寫入 RPC 標成「受限就擋」「放行」或「由模組檢查」，漏標時啟動與測試失敗；只有「擋」的 RPC 在入口查一次。呼叫者沒有帳號身分時不查，由 handler 的認證回應。
- 「由模組檢查」的兩種：身分在處理時才知道的（im 送訊息、social 互動），以及重送已成功的呼叫要回原結果的（`ConfirmCheckout`、`ExecuteRfqPublication`、`AcceptSellerQuote`、`ClaimCoupon`、`FollowStore`），以及開店（`ApplyStore`，由 seller 檢查，規格 seller §2：已有店家的帳號照原樣回應）。後者在寫入 transaction 內，鎖住買家、查過重送之後、任何寫入之前檢查：已有的結帳、發布、接受單、券、追蹤照原樣回應，新的回 `BUYER_RESTRICTED`。其餘「擋」的 RPC 沒有重送回原結果的路徑（購物車是直接寫入；`CreateReview` 重送回 `ALREADY_EXISTS`）。

## 7. 瀏覽

- `RecordVisit(buyerID, productID)` 只記買家自己的瀏覽紀錄，不帶店家、不解析商品、不發事件。商品瀏覽數屬 catalog（`backend/docs/modules/catalog.md` §12），由 client 另送 `RecordProductView`。
- `visit_history` 每個買家與商品一列，存最後瀏覽時間，不設筆數或期限。

## 8. 會員

- 沒有方案表、指派表與指派入口：每個買家的權益都是 `free` 方案，額度是 `internal/membership` 的具名常數 `DefaultMonthlyAnswerLimit`（100，值與歷史 seed `*_buyer_membership_plan_seeds.sql` 的 free 列相同）。步驟 11e 刪除 `memberships`、11g 刪除 `membership_plans` 與後台方案 RPC；計費或指派入口要做時重新設計方案模型。
- 額度月週期以 stint 的建立時間為錨點逐月滾動，月底 clamp，不回補。時間由注入的 clock 提供。

## 9. 讀取模型與輸入邊界

- 清單只回 ID 與時間。`BatchDisplay` 對 CLOSED 回 `Deleted=true`、名稱、頭像與頭像資產 ID 為 nil；`BatchMeta` 與單筆 profile 不曝露 CLOSED 的 PII。
- `ResolvePrincipals` 只回存活 stint；CLOSED 與未知 ID 不在 map，legacy adapter 由差集產生 `unresolved_ids`。`BuyerIDsByAccount` 最多回一個（含已關閉）。
- 墓碑文字由 client（Connect 卡片的 `deleted`）與 legacy adapter 呈現，模組不存或回傳墓碑字串。
- 公開 ID 必須為正數；批次 ID 上限 `MaxBatchSize`（100），空批次允許，只在模組檢查（handler 只解析 ID）；清單上限 100。檢查在存取資料庫之前。
- 事件原子發布，帶 UUIDv7 與注入 clock 的 `OccurredAt`。

## 10. 公開讀取介面（pub_*）的語意

形狀宣告在 `db/pub.sql`，定義在 `db/objects.sql` 與手寫的 migration；形狀的清單在 `AGENTS.md`。

- `pub_inactive_buyers()`：此刻不是營運中的買家，申請刪除起就算，買家寫的內容從那一刻起不公開。social 在 `BuyerDeletionRequested`、`BuyerDeleted` 的同 transaction 訂閱者，把這個事實複製進自己的 `inactive_authors` 並讓內容重新求值，讀取與 `reevaluate_*` 只讀複本。函式給 social 每日對帳的 Go 查詢核對複本是否漏了，也給 review 的讀取過濾（EXISTS，申請刪除起就隱藏），不給 trigger 或旗標的求值呼叫。
- `pub_closed_buyers()`：此刻已關閉（CLOSED）的買家，不含刪除中，列永久保留，沒有時間參數。給 im、crm 的讀取過濾，與 catalog 的補貨通知與訂閱清單。`LockNotClosed(ctx, buyerID)` 是對應的寫入守門：在呼叫方的 transaction 內以 `FOR KEY SHARE`（與 `LockActive` 共用 `LockBuyerShared`）確認買家尚未關閉，ACTIVE 與 PENDING_DELETION 都放行，已關閉與不存在回 NotFound，沒有 transaction 時回錯誤；`BeginDeletion` 與 `CloseForDeletion` 的 `FOR UPDATE` 要等它提交（`TestClosedBuyersAndLockNotClosed`、`TestLockNotClosedBlocksBeginDeletionUntilCommit`）。`ClosedByAccount(ctx, accountID)` 是 `ShareLockByAccount` 的不上鎖版本，給 notification 收件人檢查（`TestClosedByAccountAgreesWithTheLockingReadWithoutTakingALock`）。`RequireActive`、`RequireNotClosed` 是不上鎖的版本，錯誤與 `LockActive`、`LockNotClosed` 相同，給讀取過濾與補掃都涵蓋晚寫入列的路徑（review、crm、im、assistant、cart；`TestRequireChecksRefuseLikeTheLockingChecksWithoutTakingALock`）。
- `LockAnyStint(ctx, buyerID)`：在呼叫方的 transaction 內以 `FOR KEY SHARE` 鎖買家列，不看狀態，已關閉與已清除個資的也鎖得到，不存在回 NotFound。只給 moderation 對買家下警告用（`TestLockAnyStintLocksAClosedBuyer`）。
- `pub_erasable_buyers()`：已放行清除（`erasable_at` 有值）的買家，列永久保留。給其他模組的清除補跑 job；不拿來決定對外隱藏。
- `pub_blocked_buyers()`、`pub_blocked_stores()`：封鎖的現況，一列一個封鎖，強一致，沒有時間參數，不建投影；兩種對象各一個函式，不共用 kind 欄位。social 在公開可讀述詞內以 `EXISTS (SELECT 1 FROM buyer.pub_blocked_stores() b WHERE b.blocker_buyer_id = $1 AND b.store_id = $2)` 檢查觀看者封鎖了店，以兩個 `pub_blocked_buyers()` 的 EXISTS（兩個方向）檢查兩位買家之間的封鎖。函式會被內聯，走各表的主鍵或反向索引。

## 11. 已知限制

- buyer_id 與 address_id 是數字 ID，不是 UUID。
- social-service 的 `GetSubscribersList` 由 legacy adapter 以有界 offset 轉接（`SubscribersOffset`）。gateway buyer REST 不由 legacy server 承接，不提供 offset 或 `GetSavedItems` 形狀。
- 換圖與關閉都在呼叫者的 transaction 內呼叫 media 的 `Confirm`、`MarkDeleted`（同一個 Postgres）。
- 預設額度是 placeholder 常數。
