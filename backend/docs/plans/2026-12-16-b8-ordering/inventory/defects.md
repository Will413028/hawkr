<!-- 快照 commit afc5717c8（branch dev）；產生指令：逐檔閱讀 backend/services/java/order-service/src/main/java 並以 rg 反查呼叫方；每條都附證據行；未執行任何程式 -->
# B8 現有訂單系統的缺陷與反常（唯讀盤點）

路徑前綴 `J` = `backend/services/java/order-service/src/main/java/io/github/will413028/hawkr/order/`。處置欄：修（新模組寫對）、接受（舊行為不照搬且不另處理）、待決（需 Will 或計畫決定）。

## D-1 訂單走不到已送達與已完成，沒有自動完成
- 位置：`J`repository/OrderRepository.java:274（updateOrderDelivered 只有測試呼叫）、:297（findAutoCompleteOrders 無呼叫）、service/OrderService.java:638（confirmReceipt 要求 DELIVERED）。
- 症狀：出貨服務已刪（B3），沒有任何路徑把訂單推到 DELIVERED；確認收貨因此永遠失敗，COMPLETED 與撥款也不會發生。
- 處置：接受（B8 新狀態機取代；與 ADR fulfillment-b3-execution-decisions P3「訂單停在 PAID」一致）。

## D-2 結帳與確認收貨依賴的 cart、media gRPC 目標已不存在
- 位置：`J`grpc/client/CartGrpcClient.java:41,53,66；grpc/client/MediaGrpcClient.java:32,49；backend/docker-compose-local.yml:142-143（CART_SERVICE_HOST 指向不存在的 cart-service）；單體無 CartService／MediaService 的 gRPC server（見 outbound.csv）。
- 症狀：結帳鎖購物車、建單後清購物車、確認收貨的照片轉正都會連線失敗（本機環境）。
- 處置：接受（B8 以 in-process cart.RemovePurchased 與 media Confirm 取代）。

## D-3 付款成功事件的金額沒有與訂單應收比對
- 位置：`J`mq/PaymentEventHandler.java:94-103（只擋金額小於 0 與 ZERO_AMOUNT）、:143-200（handlePendingPaymentOrder 取事件金額寫 financial_logs，未與 total_actual_amount 比較）。
- 症狀：付款金額不符時訂單仍被標為已付款，且入帳以事件金額記帳。
- 處置：修（新模組在 `PaymentChanged` 訂閱同 tx 讀 payment 的付款單並比對訂單應收 `payable_amount` 與幣別；金額不符不轉 `PAID` 並記 error log，不另增對外錯誤原因）。

## D-4 已付款訂單收到第二筆付款成功被忽略，沒有退款
- 位置：`J`mq/PaymentEventHandler.java:124-125（status==PAID 只記 log）。
- 症狀：重複付款（不同 transaction_id）時第二筆錢沒有任何退款路徑；去重表只擋同 transaction_id。
- 處置：修（新模組：已付款訂單收到不同 payment 的成功 → 自動全額退款 job，與 CANCELLED 路徑同機制；payment 規則「同訂單只允許一張有效付款單」若已擋住則記為「已受保護」，待 payment 規格確認）。

## D-5 order.cancelled 只在有庫存扣減紀錄時才發
- 位置：`J`service/OrderService.java:373-377（findDeductByOrderNo 為 null 或非 SUCCESS 就 return）。
- 症狀：沒有庫存扣減紀錄的訂單（例如 RFQ 非目錄商品訂單）取消時不發 order.cancelled，invoice-service 與通知不會收到取消。
- 處置：修（新模組每筆取消都發；庫存歸還與事件發送分開判斷）。

## D-6 order.sales.accumulated 在付款成功時發，不是完成時
- 位置：`J`mq/PaymentEventHandler.java:236-257；對照 backend/docs/modules/catalog.md:22 與 ADR 2026-11-24-catalog-from-scratch-design（銷量於訂單完成累計）。
- 症狀：事件名與規格的「完成」口徑不一致；已付款後被取消／退款的訂單銷量不會扣回。
- 處置：修（D4 已決：於訂單完成同 tx 呼叫 `catalog.RecordSales` 累計銷量；取消與全額退款不計，N5）。

## D-7 確認收貨先處理照片再驗證訂單歸屬與狀態
- 位置：`J`grpc/OrderGrpcService.java:517-549（FinalizeImages／LinkImages）早於 :560 之後的 confirmReceipt 驗證。
- 症狀：非本人或狀態不符的請求也會把上傳的媒體轉正並登記引用，失敗後留下孤兒引用。
- 處置：修（新模組先驗證再 Confirm 媒體，同 tx 或失敗清除）。

## D-8 AfterSalesCountdownConsumer 例外一律 ack
- 位置：`J`mq/AfterSalesCountdownConsumer.java:62-64（finally basicAck）。
- 症狀：暫停／恢復處理失敗時訊息被丟棄，倒數狀態與售後案件不一致；CountdownRecoveryWorker 每日一次補救。
- 處置：接受（倒數機制預計刪除，見 schedulers.csv；若保留需改為失敗不 ack 或進 DLQ）。

## D-9 outbox 補通知 account id 失敗時用 "0"
- 位置：`J`mq/OrderOutboxPublisher.java:84,96,103（resolveOrZero）。
- 症狀：buyer／seller 反查失敗時事件仍送出，下游收到 account id "0"。
- 處置：接受（outbox 與 enrichment 刪除；新通知以 store_id／buyer_id 在 notification 內解析）。

## D-10 order_outbox 沒有清除
- 位置：`J`worker/TaskCleanupJob.java:55-59（只清五個任務表，不含 order_outbox）。
- 症狀：SENT 的 outbox 永遠累積。
- 處置：接受（表刪除）。

## D-11 服務間 RPC 缺少內部呼叫檢查
- 位置：`J`grpc/OrderGrpcService.java:280（CreateRfqOrder）、:1596（GetOrderInvoiceSnapshotInternal）、:1675（ReviseOrderInvoiceSnapshotInternal）有 GrpcAuthContext.isInternalCall()；其他內部用途 RPC（CancelOrderInternal :1523、HasOrderBetween :1572、GetOrderForPayment :784、GetOrderForAfterSales :1488、GetOrderForReview :830 等）沒有；backend/docker-compose-local.yml:131 INTERNAL_AUTH_MODE 預設寬鬆。
- 症狀：持有一般使用者身分的呼叫者可以呼叫內部 RPC；正式環境預設值未查到（未驗證）。
- 處置：接受（B8 後內部 API 為 in-process 方法；對外 Connect 只暴露買家／賣家／後台）。不寫 legacy orderserver 轉接層（ADR 2026-12-16 invoice-retirement D4），內部 RPC 隨 B8a 刪除，沒有東西需要補檢查。

## D-12 refund_requests 沒有寫入者
- 位置：`J`service/OrderService.java:443（唯讀）；rg 無 insert／updateStatus 呼叫。
- 症狀：GetAdminOrderDetail 的退款歷史永遠空。
- 處置：接受（表刪除；退款歷史改讀 payment（RefundsByRequestKeys、LatestRefundsByOrderNos））。

## D-13 優惠券釋放有兩條路徑
- 位置：`J`service/OrderService.java（enqueueCouponReleaseIfHeld → coupon_consumption_tasks RELEASE）與 grpc/OrderGrpcService.java:335,1551（直接 releaseCouponForOrder）。
- 症狀：同一取消可能釋放兩次，仰賴 coupon 端冪等。
- 處置：接受（新模組同 tx 單一路徑 coupon.Release）。

## D-14 結帳快照在驗證前就 getAndDelete
- 位置：`J`checkout/CheckoutService.java:311（getAndDelete）、:278（set）。
- 症狀：confirm 因驗證失敗（庫存、券）後快照已刪，使用者需重新 preview；併發重送第二個請求得到 CHECKOUT_EXPIRED 而非既有訂單。
- 處置：修（單一 tx 結帳、冪等鍵；不用 Redis）。

## D-15 order_no 可碰撞且無重試
- 位置：`J`service/OrderNoGenerator.java:13-16（"O"+TSID%10^9）；ADR 2026-09-25-row-identity-by-data-kind:73。
- 症狀：十億空間內碰撞時 UNIQUE 違反以 500 回應，沒有重試。
- 處置：修（B8 重新設計 order_no；計畫明列）。

## D-16 convergeIfAlreadyPaid 可能留下待付款訂單
- 位置：`J`service/OrderExpiryCancellationService.java:57-70,85-95（以 payment 的 detail 組成假的 payment.success 事件）；mq/PaymentEventHandler.java:99-103。
- 症狀：金額解析為 0 時事件被靜默拒絕，訂單停在 PENDING_PAYMENT 而 payment 已 PAID，下一輪又被跳過。
- 處置：修（in-process 直接讀 payment 狀態收斂，金額取訂單應收，不經偽造事件）。

## D-17 死碼與死欄位
- 位置：OrderService.getOrderForShipping（`J`service/OrderService.java:612）；BuyerGrpcClient.getAddress（`J`grpc/client/BuyerGrpcClient.java:48）；OrderEventPublisher.publishOrderPaid（mq/OrderEventPublisher.java:31）；OrderConstants 的 REDIS_KEY_ORDER_SEQ／ORDER_NO_PREFIX／REFUND_REQUEST_NO_PREFIX；gateway 的 GetBuyerOrdersForSeller／GetTopSellersByRevenue 包裝（backend/gateway/internal/grpc/order_client.go:95,131，無 handler）；orders 的舊物流與 shipment backstop 欄（V3、V10、V1）。
- 症狀：占位與誤導。
- 處置：接受（不照搬）。

## D-18 seller.order.updated 在 @Transactional 內直接發 SSE
- 位置：`J`mq/OrderEventPublisher.java:49-99；呼叫處 service/OrderCompletionTxHandler.java:67、mq/PaymentEventHandler.java:202。
- 症狀：交易回滾後事件已送出，賣家工作區顯示未成立的狀態；且 Go 端沒有任何消費者（rg 只有 pkg/mq 定義）。
- 處置：接受（改 notification.PublishSellerWorkspace，提交後送）。

## D-19 建單失敗補償與 order.cancelled 的庫存歸還重疊
- 位置：`J`checkout/CheckoutService.java:419-433（reserveCoupon 失敗 → releaseStockAfterCancel）與 service/OrderService.java:373-416。
- 症狀：兩條歸還路徑，靠 catalog 的冪等不重複歸還。
- 處置：接受（單一 tx 回滾後消失）。
