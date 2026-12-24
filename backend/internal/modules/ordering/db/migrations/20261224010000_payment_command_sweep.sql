CREATE INDEX "not_received_reports_approved" ON "ordering"."not_received_reports" ("order_id") WHERE (status = 'APPROVED'::text);
CREATE INDEX "orders_cancelled" ON "ordering"."orders" ("id") WHERE (status = 'CANCELLED'::text);
CREATE INDEX "return_requests_received" ON "ordering"."return_requests" ("order_id") WHERE (status = 'RECEIVED'::text);
