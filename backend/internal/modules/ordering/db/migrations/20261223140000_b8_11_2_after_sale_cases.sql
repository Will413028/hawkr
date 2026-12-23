CREATE VIEW ordering.after_sale_cases AS
SELECT r.id, r.order_id, r.requested_at AS created_at, r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK') AS is_open FROM ordering.return_requests r
UNION ALL
SELECT n.id, n.order_id, n.reported_at, n.status = 'REPORTED' FROM ordering.not_received_reports n;
