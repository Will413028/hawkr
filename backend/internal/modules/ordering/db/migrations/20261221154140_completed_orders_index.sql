CREATE INDEX "orders_status_completed_at" ON "ordering"."orders" ("completed_at") WHERE ((status = 'COMPLETED'::text) AND (completed_at IS NOT NULL));
