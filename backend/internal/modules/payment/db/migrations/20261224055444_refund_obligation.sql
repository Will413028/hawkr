ALTER TABLE "payment"."refunds" DROP CONSTRAINT "refunds_external_id_check", DROP CONSTRAINT "refunds_external_state_check", DROP CONSTRAINT "refunds_failure_check", DROP CONSTRAINT "refunds_failure_reason_check", DROP CONSTRAINT "refunds_succeeded_check", DROP CONSTRAINT "refunds_status_check", ADD CONSTRAINT "refunds_status_check" CHECK (status = ANY (ARRAY['PENDING'::text, 'REFUNDING'::text, 'ANOMALY'::text, 'NEEDS_ACTION'::text, 'SUCCEEDED'::text, 'REFUNDED_EXTERNALLY'::text, 'RECOVERED_BY_DISPUTE'::text, 'WAIVED'::text])), DROP COLUMN "external_refund_id", DROP COLUMN "failure_reason";
CREATE TABLE "payment"."refund_closures" (
  "id" uuid NOT NULL,
  "refund_id" uuid NOT NULL,
  "kind" text NOT NULL,
  "admin_id" bigint NOT NULL,
  "reason" text NULL,
  "reference" text NULL,
  "transferred_on" date NULL,
  "created_at" timestamptz NOT NULL,
  "voided_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "refund_closures_refund_id_fkey" FOREIGN KEY ("refund_id") REFERENCES "payment"."refunds" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "refund_closures_external_check" CHECK ((kind = 'REFUNDED_EXTERNALLY'::text) = (transferred_on IS NOT NULL)),
  CONSTRAINT "refund_closures_kind_check" CHECK (kind = ANY (ARRAY['REFUNDED_EXTERNALLY'::text, 'RECOVERED_BY_DISPUTE'::text, 'WAIVED'::text])),
  CONSTRAINT "refund_closures_reason_check" CHECK ((reason IS NULL) OR ((char_length(reason) >= 1) AND (char_length(reason) <= 255))),
  CONSTRAINT "refund_closures_reason_kind_check" CHECK ((kind <> 'WAIVED'::text) OR (reason IS NOT NULL)),
  CONSTRAINT "refund_closures_reference_check" CHECK ((reference IS NULL) OR ((char_length(reference) >= 1) AND (char_length(reference) <= 255))),
  CONSTRAINT "refund_closures_reference_kind_check" CHECK ((kind = 'WAIVED'::text) = (reference IS NULL))
);
CREATE UNIQUE INDEX "refund_closures_active" ON "payment"."refund_closures" ("refund_id") WHERE (voided_at IS NULL);
CREATE INDEX "refund_closures_dispute" ON "payment"."refund_closures" ("reference") WHERE ((kind = 'RECOVERED_BY_DISPUTE'::text) AND (voided_at IS NULL));
CREATE INDEX "refund_closures_refund" ON "payment"."refund_closures" ("refund_id");
ALTER TABLE "payment"."refund_attempts" DROP CONSTRAINT "refund_attempts_state_check", ADD CONSTRAINT "refund_attempts_state_check" CHECK ((state IS NULL) OR (state = ANY (ARRAY['REFUNDING'::text, 'SUCCEEDED'::text, 'FAILED'::text, 'ANOMALY'::text]))), DROP CONSTRAINT "refund_attempts_state_external_check", ADD CONSTRAINT "refund_attempts_state_external_check" CHECK ((COALESCE(state, ''::text) <> ALL (ARRAY['REFUNDING'::text, 'SUCCEEDED'::text])) OR (external_refund_id IS NOT NULL)), ADD CONSTRAINT "refund_attempts_failure_check" CHECK ((COALESCE(state, ''::text) = ANY (ARRAY['FAILED'::text, 'ANOMALY'::text])) = (failure_reason IS NOT NULL)), ADD CONSTRAINT "refund_attempts_failure_reason_check" CHECK ((failure_reason IS NULL) OR ((char_length(failure_reason) >= 1) AND (char_length(failure_reason) <= 200))), ADD CONSTRAINT "refund_attempts_terminal_closed_check" CHECK ((COALESCE(state, ''::text) <> ALL (ARRAY['FAILED'::text, 'SUCCEEDED'::text])) OR (closed_at IS NOT NULL)), ADD COLUMN "failure_reason" text NULL;
CREATE INDEX "refund_attempts_refunding" ON "payment"."refund_attempts" ("refund_id") WHERE (state = 'REFUNDING'::text);
CREATE TABLE "payment"."refund_duplicates" (
  "id" uuid NOT NULL,
  "refund_id" uuid NOT NULL,
  "attempt_id" uuid NOT NULL,
  "found_at" timestamptz NOT NULL,
  "resolution" text NULL,
  "resolved_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "refund_duplicates_attempt_id_fkey" FOREIGN KEY ("attempt_id") REFERENCES "payment"."refund_attempts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "refund_duplicates_refund_id_fkey" FOREIGN KEY ("refund_id") REFERENCES "payment"."refunds" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "refund_duplicates_resolution_check" CHECK ((resolution IS NULL) OR (resolution = ANY (ARRAY['RECOVERED'::text, 'ABSORBED'::text]))),
  CONSTRAINT "refund_duplicates_resolved_check" CHECK ((resolution IS NULL) = (resolved_at IS NULL))
);
CREATE UNIQUE INDEX "refund_duplicates_attempt" ON "payment"."refund_duplicates" ("attempt_id");
CREATE INDEX "refund_duplicates_open" ON "payment"."refund_duplicates" ("found_at", "id") WHERE (resolution IS NULL);
CREATE INDEX "refund_duplicates_refund" ON "payment"."refund_duplicates" ("refund_id");
CREATE VIEW payment.refund_deductions AS
SELECT r.id, r.payment_order_id, o.payment_id, r.amount, r.status,
    COALESCE(r.settlement_amount, CASE WHEN r.status IN ('NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE') THEN round(o.settlement_amount::numeric * r.amount / o.amount)::bigint END) AS settlement_amount
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id;

CREATE VIEW payment.refund_current_attempts AS
SELECT DISTINCT ON (a.refund_id) a.refund_id, a.id AS attempt_id, a.external_refund_id, a.failure_reason
FROM payment.refund_attempts a
ORDER BY a.refund_id,
    (COALESCE(a.state, '') = 'ANOMALY') DESC,
    (COALESCE(a.state, '') = 'SUCCEEDED') DESC,
    (COALESCE(a.state, '') = 'REFUNDING') DESC,
    (a.closed_at IS NOT NULL AND a.state IS NULL),
    a.created_at DESC, a.id DESC;
