-- name: GetOrderRefundable :one
SELECT o.fully_refunded, GREATEST(o.payable_amount - COALESCE(o.refunded_amount, 0), 0)::bigint AS refundable
FROM ordering.order_refunds o
WHERE o.id = @order_id;

-- name: CountReturnRequests :one
SELECT COUNT(*) AS total, COUNT(*) FILTER (WHERE status = 'RECEIVED') AS received
FROM ordering.return_requests
WHERE order_id = @order_id;

-- name: CountNotReceivedReports :one
SELECT COUNT(*)
FROM ordering.not_received_reports
WHERE order_id = @order_id;

-- name: GetReturnRequestByRequestID :one
SELECT id
FROM ordering.return_requests
WHERE order_id = @order_id AND request_id = @request_id;

-- name: GetNotReceivedReportByRequestID :one
SELECT id
FROM ordering.not_received_reports
WHERE order_id = @order_id AND request_id = @request_id;

-- name: InsertReturnRequest :exec
INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, description, requested_at, respond_due_at)
VALUES (@id, @order_id, @request_id, 'REQUESTED', @reason_code, @description, @requested_at, @respond_due_at);

-- name: InsertNotReceivedReport :exec
INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, description, reported_at, respond_due_at)
VALUES (@id, @order_id, @request_id, 'REPORTED', @description, @reported_at, @respond_due_at);

-- name: InsertAfterSaleEvidence :exec
INSERT INTO ordering.after_sale_evidence (id, return_request_id, not_received_report_id, asset_id, role)
VALUES (@id, @return_request_id, @not_received_report_id, @asset_id, @role);

-- name: LockReturnRequest :one
SELECT id, order_id, status, reason_code, respond_due_at, responded_at, ship_back_due_at, shipped_back_at, confirm_due_at, confirm_extended_at,
    received_by, return_carrier_code, return_carrier_name, return_tracking_no
FROM ordering.return_requests
WHERE id = @id
FOR UPDATE;

-- name: LockNotReceivedReport :one
SELECT id, order_id, status, respond_due_at, responded_at
FROM ordering.not_received_reports
WHERE id = @id
FOR UPDATE;

-- name: ApproveReturnRequest :execrows
UPDATE ordering.return_requests
SET status = 'APPROVED', responded_at = @responded_at, ship_back_due_at = @ship_back_due_at,
    return_receiver_name = @receiver_name, return_receiver_phone = @receiver_phone, return_region_code = @region_code,
    return_postal_code = @postal_code, return_administrative_area = @administrative_area, return_locality = @locality,
    return_address_line1 = @address_line1, return_address_line2 = @address_line2, return_shipping_payer = @shipping_payer,
    return_carrier_code = sqlc.narg('carrier_code'), return_carrier_name = sqlc.narg('carrier_name'), return_tracking_no = sqlc.narg('tracking_no')
WHERE id = @id AND status = 'REQUESTED';

-- name: RejectReturnRequest :execrows
UPDATE ordering.return_requests
SET status = 'REJECTED', responded_at = @at, reject_reason = @reject_reason, closed_at = @at
WHERE id = @id AND status = 'REQUESTED';

-- name: ReceiveReturnRequest :execrows
UPDATE ordering.return_requests
SET status = 'RECEIVED', responded_at = COALESCE(sqlc.narg('responded_at')::timestamptz, responded_at), received_at = @at, closed_at = @at,
    refund_amount = @refund_amount, short_refund_reason = @short_refund_reason, received_by = @received_by
WHERE id = @id AND status = @from_status;

-- name: WithdrawReturnRequest :execrows
UPDATE ordering.return_requests
SET status = 'WITHDRAWN', closed_at = @at
WHERE id = @id AND status = 'REQUESTED';

-- name: LapseReturnRequest :execrows
UPDATE ordering.return_requests
SET status = 'LAPSED', closed_at = @at
WHERE id = @id AND status = 'APPROVED';

-- name: ShipReturnRequest :execrows
UPDATE ordering.return_requests
SET status = 'SHIPPED_BACK', return_carrier_code = @carrier_code, return_carrier_name = @carrier_name, return_tracking_no = @tracking_no,
    shipped_back_at = @shipped_back_at, confirm_due_at = @confirm_due_at
WHERE id = @id AND status = 'APPROVED';

-- name: ExtendReturnConfirmation :execrows
UPDATE ordering.return_requests
SET confirm_due_at = @confirm_due_at, confirm_extended_at = @extended_at
WHERE id = @id AND status = 'SHIPPED_BACK' AND confirm_extended_at IS NULL;

-- name: ApproveNotReceivedReport :execrows
UPDATE ordering.not_received_reports
SET status = 'APPROVED', responded_at = sqlc.narg('responded_at'), closed_at = @at, refund_amount = @refund_amount
WHERE id = @id AND status = 'REPORTED';

-- name: RejectNotReceivedReport :execrows
UPDATE ordering.not_received_reports
SET status = 'REJECTED', responded_at = @at, reject_reason = @reject_reason, closed_at = @at
WHERE id = @id AND status = 'REPORTED';

-- name: WithdrawNotReceivedReport :execrows
UPDATE ordering.not_received_reports
SET status = 'WITHDRAWN', closed_at = @at
WHERE id = @id AND status = 'REPORTED';

-- name: GetOpenNotReceivedReportID :one
SELECT id
FROM ordering.not_received_reports
WHERE order_id = @order_id AND status = 'REPORTED'
FOR UPDATE;

-- name: SetCompletionDue :execrows
UPDATE ordering.orders
SET completion_due_at = @completion_due_at
WHERE id = @id AND status = 'SHIPPED';

-- name: InsertSellerRefund :exec
INSERT INTO ordering.seller_refunds (id, order_id, amount, reason, created_at)
VALUES (@id, @order_id, @amount, @reason, @created_at);

-- name: ListDueReturnResponses :many
SELECT id
FROM ordering.return_requests
WHERE status = 'REQUESTED' AND respond_due_at <= @now AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: ListDueNotReceivedResponses :many
SELECT id
FROM ordering.not_received_reports
WHERE status = 'REPORTED' AND respond_due_at <= @now AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: ListUnshippedReturns :many
SELECT id
FROM ordering.return_requests
WHERE status = 'APPROVED' AND ship_back_due_at <= @now::timestamptz AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: ListDueReturnConfirmations :many
SELECT id
FROM ordering.return_requests
WHERE status = 'SHIPPED_BACK' AND confirm_due_at <= @now::timestamptz AND id > @after_id
ORDER BY id ASC
LIMIT @batch_size;

-- name: ListOrderAfterSaleAssets :many
SELECT e.id, e.asset_id
FROM ordering.after_sale_evidence e
LEFT JOIN ordering.return_requests r ON r.id = e.return_request_id
LEFT JOIN ordering.not_received_reports n ON n.id = e.not_received_report_id
WHERE COALESCE(r.order_id, n.order_id) = @order_id
ORDER BY e.id ASC;

-- name: DeleteAfterSaleEvidence :exec
DELETE FROM ordering.after_sale_evidence
WHERE id = ANY (@ids::uuid[]);

-- name: RefundBasis :one
SELECT o.order_no, x.amount
FROM (
    SELECT r.order_id, COALESCE(r.refund_amount, 0)::bigint AS amount FROM ordering.return_requests r
    WHERE sqlc.arg(kind)::text = 'return' AND r.id = sqlc.arg(id)::uuid AND r.status = 'RECEIVED'
    UNION ALL
    SELECT n.order_id, COALESCE(n.refund_amount, 0)::bigint FROM ordering.not_received_reports n
    WHERE sqlc.arg(kind)::text = 'notreceived' AND n.id = sqlc.arg(id)::uuid AND n.status = 'APPROVED'
    UNION ALL
    SELECT s.order_id, s.amount FROM ordering.seller_refunds s
    WHERE sqlc.arg(kind)::text = 'sellerrefund' AND s.id = sqlc.arg(id)::uuid
) x
JOIN ordering.orders o ON o.id = x.order_id;

-- name: RevokeReturnRefund :execrows
UPDATE ordering.return_requests
SET refund_revoked_at = sqlc.arg(revoked_at)::timestamptz
WHERE id = sqlc.arg(id) AND status = 'RECEIVED' AND refund_amount = sqlc.arg(amount)::bigint AND refund_revoked_at IS NULL;

-- name: RevokeNotReceivedRefund :execrows
UPDATE ordering.not_received_reports
SET refund_revoked_at = sqlc.arg(revoked_at)::timestamptz
WHERE id = sqlc.arg(id) AND status = 'APPROVED' AND refund_amount = sqlc.arg(amount)::bigint AND refund_revoked_at IS NULL;

-- name: RevokeSellerRefund :execrows
UPDATE ordering.seller_refunds
SET refund_revoked_at = sqlc.arg(revoked_at)::timestamptz
WHERE id = sqlc.arg(id) AND amount = sqlc.arg(amount)::bigint AND refund_revoked_at IS NULL;

-- name: RestoreReturnRefund :exec
UPDATE ordering.return_requests
SET refund_revoked_at = NULL
WHERE id = sqlc.arg(id);

-- name: RestoreNotReceivedRefund :exec
UPDATE ordering.not_received_reports
SET refund_revoked_at = NULL
WHERE id = sqlc.arg(id);

-- name: RestoreSellerRefund :exec
UPDATE ordering.seller_refunds
SET refund_revoked_at = NULL
WHERE id = sqlc.arg(id);
