DROP INDEX "payment"."disputes_open";
ALTER TABLE "payment"."disputes" ADD CONSTRAINT "disputes_allocation_check" CHECK ((allocation IS NULL) OR (allocation = ANY (ARRAY['AUTO'::text, 'MANUAL'::text]))), ADD CONSTRAINT "disputes_amount_check" CHECK (((amount IS NULL) = (currency IS NULL)) AND ((amount IS NULL) OR (amount > 0))), ADD CONSTRAINT "disputes_debit_check" CHECK (((settlement_currency IS NULL) = (settlement_debited IS NULL)) AND ((settlement_debited IS NULL) OR (settlement_debited >= 0))), ADD COLUMN "amount" bigint NULL, ADD COLUMN "currency" text NULL, ADD COLUMN "settlement_currency" text NULL, ADD COLUMN "settlement_debited" bigint NULL, ADD COLUMN "platform_absorbed_at" timestamptz NULL, ADD COLUMN "allocation" text NULL, ADD COLUMN "debit_unreadable" boolean NOT NULL DEFAULT false;
CREATE INDEX "disputes_unsettled" ON "payment"."disputes" ("provider", "external_dispute_id") WHERE ((closed_at IS NULL) OR ((status = 'lost'::text) AND (settlement_debited IS NULL)) OR debit_unreadable);
CREATE TABLE "payment"."dispute_orders" (
  "dispute_id" uuid NOT NULL,
  "payment_order_id" uuid NOT NULL,
  "weight" bigint NOT NULL,
  "settlement_amount" bigint NULL,
  "assigned_by" bigint NULL,
  PRIMARY KEY ("dispute_id", "payment_order_id"),
  CONSTRAINT "dispute_orders_dispute_id_fkey" FOREIGN KEY ("dispute_id") REFERENCES "payment"."disputes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "dispute_orders_payment_order_id_fkey" FOREIGN KEY ("payment_order_id") REFERENCES "payment"."payment_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "dispute_orders_settlement_check" CHECK ((settlement_amount IS NULL) OR (settlement_amount >= 0)),
  CONSTRAINT "dispute_orders_weight_check" CHECK (weight >= 0)
);
CREATE INDEX "dispute_orders_order" ON "payment"."dispute_orders" ("payment_order_id");

CREATE VIEW payment.dispute_deductions AS
SELECT d.id AS dispute_id, o.id AS payment_order_id,
    (d.closed_at IS NOT NULL)::boolean AS closed,
    (d.status <> 'won' AND (d.debit_unreadable OR (d.status = 'lost' AND d.settlement_debited IS NULL)))::boolean AS awaiting_record,
    CASE WHEN d.status = 'won' THEN 0 ELSE GREATEST(COALESCE(x.settlement_amount, 0) - COALESCE((
        SELECT SUM(r.settlement_amount)
        FROM payment.refund_closures c
        JOIN payment.refund_deductions r ON r.id = c.refund_id
        WHERE c.kind = 'RECOVERED_BY_DISPUTE' AND c.voided_at IS NULL AND c.reference = d.external_dispute_id
          AND (r.payment_order_id = o.id OR (d.allocation = 'MANUAL' AND r.payment_id = d.payment_id))
    ), 0), 0) END::bigint AS amount
FROM payment.disputes d
JOIN payment.payment_orders o ON o.payment_id = d.payment_id
LEFT JOIN payment.dispute_orders x ON x.dispute_id = d.id AND x.payment_order_id = o.id
WHERE d.platform_absorbed_at IS NULL
  AND (x.dispute_id IS NOT NULL OR d.allocation IS NULL)
  AND EXISTS (SELECT 1 FROM payment.payment_attempts a WHERE a.payment_id = d.payment_id AND a.superseded_at IS NULL AND a.external_payment_id = d.external_payment_id);
