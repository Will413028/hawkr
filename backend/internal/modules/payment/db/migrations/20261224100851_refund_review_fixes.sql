DROP VIEW payment.dispute_deductions;
DROP VIEW payment.refund_deductions;
DROP FUNCTION payment.pub_review_items(timestamptz);
DROP TYPE payment.pub_review_item;
ALTER TABLE "payment"."refund_attempts" ADD CONSTRAINT "refund_attempts_settlement_check" CHECK ((settlement_amount IS NULL) = (exchange_rate IS NULL)), ADD CONSTRAINT "refund_attempts_settlement_values_check" CHECK ((settlement_amount IS NULL) OR ((settlement_amount >= 0) AND (exchange_rate > (0)::numeric))), ADD COLUMN "settlement_amount" bigint NULL, ADD COLUMN "exchange_rate" numeric NULL, ADD COLUMN "settlement_overdue_at" timestamptz NULL;
DROP INDEX "payment"."refund_duplicates_open";
CREATE INDEX "refund_duplicates_open" ON "payment"."refund_duplicates" ("id") WHERE (resolution IS NULL);
DROP INDEX "payment"."refunds_open";
ALTER TABLE "payment"."refunds" DROP CONSTRAINT "refunds_order_settlement_fk", DROP CONSTRAINT "refunds_settlement_check", DROP CONSTRAINT "refunds_settlement_values_check", DROP COLUMN "settlement_currency", DROP COLUMN "settlement_amount", DROP COLUMN "exchange_rate", DROP COLUMN "settlement_overdue_at", ADD COLUMN "status_changed_at" timestamptz NOT NULL;
CREATE INDEX "refunds_needs_action" ON "payment"."refunds" ("id") WHERE (status = 'NEEDS_ACTION'::text);
DROP INDEX "payment"."refund_closures_dispute";
DROP INDEX "payment"."refund_closures_refund";
ALTER TABLE "payment"."refund_closures" DROP CONSTRAINT "refund_closures_reference_kind_check", ADD CONSTRAINT "refund_closures_reference_kind_check" CHECK ((kind = 'REFUNDED_EXTERNALLY'::text) = (reference IS NOT NULL)), ADD CONSTRAINT "refund_closures_dispute_kind_check" CHECK ((kind = 'RECOVERED_BY_DISPUTE'::text) = (dispute_id IS NOT NULL)), ADD COLUMN "dispute_id" uuid NULL, ADD CONSTRAINT "refund_closures_dispute_id_fkey" FOREIGN KEY ("dispute_id") REFERENCES "payment"."disputes" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
CREATE INDEX "refund_closures_dispute" ON "payment"."refund_closures" ("dispute_id") WHERE (voided_at IS NULL);

CREATE TYPE payment.pub_review_item AS (
    kind TEXT,
    item_id TEXT,
    store_id BIGINT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ,
    order_no TEXT
);

CREATE FUNCTION payment.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF payment.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'PAYMENT_ACCOUNT_CREATE_FAILED'::text, a.store_id::text, a.store_id, a.create_failed_at, a.create_failed_at + INTERVAL '24 hours', NULL::text
    FROM payment.accounts a
    WHERE a.create_failed_at IS NOT NULL
    UNION ALL
    SELECT 'PAYMENT_ACCOUNT_PURGE_STUCK'::text, a.store_id::text, a.store_id, a.purge_blocked_at, a.purge_blocked_at + INTERVAL '24 hours', NULL::text
    FROM payment.accounts a
    WHERE a.purge_blocked_at IS NOT NULL
    UNION ALL
    SELECT 'PAYMENT_REFUND_NEEDS_ACTION'::text, r.id::text, o.store_id, r.status_changed_at, r.status_changed_at + INTERVAL '24 hours', o.order_no
    FROM payment.refunds r
    JOIN payment.payment_orders o ON o.id = r.payment_order_id
    WHERE r.status = 'NEEDS_ACTION'
    UNION ALL
    SELECT 'PAYMENT_REFUND_DUPLICATE'::text, d.id::text, o.store_id, d.found_at, d.found_at + INTERVAL '24 hours', o.order_no
    FROM payment.refund_duplicates d
    JOIN payment.refunds r ON r.id = d.refund_id
    JOIN payment.payment_orders o ON o.id = r.payment_order_id
    WHERE d.resolution IS NULL;
END;

CREATE VIEW payment.refund_deductions AS
SELECT r.id, r.payment_order_id, o.payment_id, r.amount, r.status,
    COALESCE(c.settlement_amount, CASE WHEN r.status IN ('NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE') THEN round(o.settlement_amount::numeric * r.amount / o.amount)::bigint END) AS settlement_amount
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
LEFT JOIN LATERAL (
    SELECT a.settlement_amount
    FROM payment.refund_attempts a
    WHERE a.refund_id = r.id
      AND CASE r.status
              WHEN 'SUCCEEDED' THEN a.state = 'SUCCEEDED'
              WHEN 'REFUNDING' THEN a.state = 'REFUNDING'
              WHEN 'ANOMALY' THEN a.state = 'ANOMALY'
              WHEN 'PENDING' THEN a.closed_at IS NULL
              ELSE false
          END
    ORDER BY EXISTS (SELECT 1 FROM payment.refund_duplicates d WHERE d.attempt_id = a.id), a.created_at, a.id
    LIMIT 1
) c ON true;

CREATE VIEW payment.dispute_deductions AS
SELECT d.id AS dispute_id, o.id AS payment_order_id,
    (d.closed_at IS NOT NULL)::boolean AS closed,
    (d.status <> 'won' AND (d.debit_unreadable OR (d.status = 'lost' AND d.settlement_debited IS NULL)))::boolean AS awaiting_record,
    CASE WHEN d.status = 'won' THEN 0 ELSE GREATEST(COALESCE(x.settlement_amount, 0) - COALESCE((
        SELECT SUM(r.settlement_amount)
        FROM payment.refund_closures c
        JOIN payment.refund_deductions r ON r.id = c.refund_id
        WHERE c.kind = 'RECOVERED_BY_DISPUTE' AND c.voided_at IS NULL AND c.dispute_id = d.id
          AND (r.payment_order_id = o.id OR (d.allocation = 'MANUAL' AND r.payment_id = d.payment_id))
    ), 0), 0) END::bigint AS amount
FROM payment.disputes d
JOIN payment.payment_orders o ON o.payment_id = d.payment_id
LEFT JOIN payment.dispute_orders x ON x.dispute_id = d.id AND x.payment_order_id = o.id
WHERE d.platform_absorbed_at IS NULL
  AND (x.dispute_id IS NOT NULL OR d.allocation IS NULL)
  AND EXISTS (SELECT 1 FROM payment.payment_attempts a WHERE a.payment_id = d.payment_id AND a.superseded_at IS NULL AND a.external_payment_id = d.external_payment_id);
