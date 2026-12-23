ALTER TABLE "ordering"."not_received_reports" ADD CONSTRAINT "not_received_reports_approved_amount_check" CHECK ((status <> 'APPROVED'::text) OR (refund_amount IS NOT NULL)), ADD CONSTRAINT "not_received_reports_refund_amount_check" CHECK ((refund_amount IS NULL) OR (refund_amount >= 0)), ADD COLUMN "request_id" uuid NOT NULL, ADD COLUMN "refund_amount" bigint NULL, ADD CONSTRAINT "not_received_reports_request_key" UNIQUE ("order_id", "request_id");
CREATE INDEX "not_received_reports_respond_due" ON "ordering"."not_received_reports" ("respond_due_at") WHERE (status = 'REPORTED'::text);
ALTER TABLE "ordering"."return_requests" DROP CONSTRAINT "return_requests_carrier_check", ADD CONSTRAINT "return_requests_carrier_check" CHECK ((return_carrier_code IS NULL) OR (return_carrier_code = ANY (ARRAY['BLACK_CAT'::text, 'HSINCHU_LOGISTICS'::text, 'CHUNGHWA_POST'::text, 'KERRY_TJ_LOGISTICS'::text, 'ECAN'::text, 'SEVEN_ELEVEN'::text, 'FAMILY_MART'::text, 'HILIFE'::text, 'OK_MART'::text, 'OTHER'::text]))), ADD CONSTRAINT "return_requests_received_by_check" CHECK ((received_by IS NULL) OR ((status = 'RECEIVED'::text) AND (received_by = ANY (ARRAY['SELLER'::text, 'DEADLINE'::text])))), ADD CONSTRAINT "return_requests_return_address_check" CHECK ((status <> ALL (ARRAY['APPROVED'::text, 'SHIPPED_BACK'::text])) OR ((return_address_line1 IS NOT NULL) AND (return_shipping_payer IS NOT NULL))), ADD CONSTRAINT "return_requests_return_carrier_name_check" CHECK ((return_carrier_name IS NULL) OR ((return_carrier_code = 'OTHER'::text) AND (char_length(return_carrier_name) >= 1) AND (char_length(return_carrier_name) <= 50))), ADD CONSTRAINT "return_requests_shipping_payer_check" CHECK ((return_shipping_payer IS NULL) OR (return_shipping_payer = ANY (ARRAY['BUYER'::text, 'SELLER'::text]))), ADD COLUMN "request_id" uuid NOT NULL, ADD COLUMN "return_receiver_name" text NULL, ADD COLUMN "return_receiver_phone" text NULL, ADD COLUMN "return_region_code" text NULL, ADD COLUMN "return_postal_code" text NULL, ADD COLUMN "return_administrative_area" text NULL, ADD COLUMN "return_locality" text NULL, ADD COLUMN "return_address_line1" text NULL, ADD COLUMN "return_address_line2" text NULL, ADD COLUMN "return_shipping_payer" text NULL, ADD COLUMN "return_carrier_name" text NULL, ADD COLUMN "confirm_extended_at" timestamptz NULL, ADD COLUMN "received_by" text NULL, ADD CONSTRAINT "return_requests_request_key" UNIQUE ("order_id", "request_id");
CREATE INDEX "return_requests_confirm_due" ON "ordering"."return_requests" ("confirm_due_at") WHERE (status = 'SHIPPED_BACK'::text);
CREATE INDEX "return_requests_respond_due" ON "ordering"."return_requests" ("respond_due_at") WHERE (status = 'REQUESTED'::text);
CREATE INDEX "return_requests_ship_back_due" ON "ordering"."return_requests" ("ship_back_due_at") WHERE (status = 'APPROVED'::text);
CREATE TABLE "ordering"."seller_refunds" (
  "id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  "request_id" uuid NOT NULL,
  "amount" bigint NOT NULL,
  "reason" text NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "seller_refunds_request_key" UNIQUE ("order_id", "request_id"),
  CONSTRAINT "seller_refunds_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "ordering"."orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "seller_refunds_amount_check" CHECK (amount > 0),
  CONSTRAINT "seller_refunds_reason_check" CHECK ((char_length(reason) >= 1) AND (char_length(reason) <= 500))
);

CREATE OR REPLACE VIEW ordering.order_refunds AS
SELECT o.id, o.order_no, o.buyer_id, o.store_id, o.status, o.currency, o.payable_amount, o.discount_amount,
    o.placed_at, o.paid_at, o.completed_at, o.cancelled_at,
    refunds.amount AS refunded_amount,
    COALESCE(refunds.amount >= o.payable_amount, false)::boolean AS fully_refunded,
    (o.status = 'COMPLETED' AND NOT COALESCE(refunds.amount >= o.payable_amount, false))::boolean AS has_spending,
    GREATEST(o.payable_amount - COALESCE(refunds.amount, 0), 0)::bigint AS net_amount
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(x.amount)::bigint AS amount
    FROM (
        SELECT r.refund_amount AS amount FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status = 'RECEIVED'
        UNION ALL
        SELECT n.refund_amount FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED'
        UNION ALL
        SELECT s.amount FROM ordering.seller_refunds s WHERE s.order_id = o.id
    ) x
) refunds;
