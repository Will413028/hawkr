ALTER TABLE "payment"."payment_orders" ADD CONSTRAINT "payment_orders_blocked_pair_check" CHECK ((settle_blocked_reason IS NULL) = (settle_blocked_at IS NULL)), ADD CONSTRAINT "payment_orders_blocked_reason_check" CHECK ((settle_blocked_reason IS NULL) OR (settle_blocked_reason = ANY (ARRAY['FACTS_PENDING'::text, 'ACCOUNT_INACTIVE'::text, 'PROVIDER_REFUSED'::text, 'PLATFORM_BALANCE'::text, 'PROVIDER_THROTTLED'::text, 'RECONCILE_ERROR'::text]))), ADD CONSTRAINT "payment_orders_blocked_released_check" CHECK ((settle_blocked_reason IS NULL) OR (released_at IS NOT NULL)), ADD CONSTRAINT "payment_orders_retry_check" CHECK ((settle_retry_at IS NULL) OR ((settle_blocked_reason IS NOT NULL) AND (settle_blocked_reason = ANY (ARRAY['PLATFORM_BALANCE'::text, 'PROVIDER_THROTTLED'::text])))), ADD COLUMN "released_at" timestamptz NULL, ADD COLUMN "settle_blocked_reason" text NULL, ADD COLUMN "settle_blocked_at" timestamptz NULL, ADD COLUMN "settle_retry_at" timestamptz NULL;
CREATE INDEX "payment_orders_blocked" ON "payment"."payment_orders" ("settle_blocked_at", "id") WHERE (settle_blocked_reason IS NOT NULL);
CREATE INDEX "payment_orders_retry" ON "payment"."payment_orders" ("settle_retry_at") WHERE (settle_retry_at IS NOT NULL);
CREATE INDEX "payment_orders_store_released" ON "payment"."payment_orders" ("store_id") WHERE (released_at IS NOT NULL);
DROP INDEX "payment"."refunds_topup_sending";
ALTER TABLE "payment"."refunds" DROP CONSTRAINT "refunds_failed_releases_waiting_check", DROP CONSTRAINT "refunds_reversal_after_acceptance_check", DROP CONSTRAINT "refunds_reversal_amount_check", DROP CONSTRAINT "refunds_reversal_none_check", DROP CONSTRAINT "refunds_reversal_not_started_check", DROP CONSTRAINT "refunds_reversal_reason_check", DROP CONSTRAINT "refunds_reversal_recovered_check", DROP CONSTRAINT "refunds_reversal_reversed_check", DROP CONSTRAINT "refunds_reversal_status_check", DROP CONSTRAINT "refunds_topup_called_check", DROP CONSTRAINT "refunds_topup_external_check", DROP CONSTRAINT "refunds_topup_lookup_failures_check", DROP CONSTRAINT "refunds_topup_only_failed_check", DROP CONSTRAINT "refunds_topup_reason_check", DROP CONSTRAINT "refunds_topup_reversed_check", DROP CONSTRAINT "refunds_topup_reversed_only_done_check", DROP CONSTRAINT "refunds_topup_status_check", DROP COLUMN "reversal_amount", DROP COLUMN "reversal_status", DROP COLUMN "reversal_recovered", DROP COLUMN "reversal_reason", DROP COLUMN "transfer_deducted", DROP COLUMN "topup_status", DROP COLUMN "topup_reason", DROP COLUMN "topup_idempotency_key", DROP COLUMN "topup_called_at", DROP COLUMN "topup_external_id", DROP COLUMN "topup_lookup_failures", DROP COLUMN "topup_reversed_amount";
CREATE TABLE "payment"."movements" (
  "id" uuid NOT NULL,
  "payment_order_id" uuid NOT NULL,
  "kind" text NOT NULL,
  "target_movement_id" uuid NULL,
  "amount" bigint NOT NULL,
  "destination_account_id" text NULL,
  "status" text NOT NULL DEFAULT 'CALLING',
  "failure_reason" text NULL,
  "provider_error_code" text NULL,
  "retry_approved_at" timestamptz NULL,
  "external_id" text NULL,
  "lookup_failures" integer NOT NULL DEFAULT 0,
  "send_count" integer NOT NULL DEFAULT 0,
  "called_at" timestamptz NULL,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "movements_payment_order_id_fkey" FOREIGN KEY ("payment_order_id") REFERENCES "payment"."payment_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "movements_target_movement_id_fkey" FOREIGN KEY ("target_movement_id") REFERENCES "payment"."movements" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "movements_amount_check" CHECK (amount > 0),
  CONSTRAINT "movements_anomaly_reason_check" CHECK ((status <> 'ANOMALY'::text) OR (failure_reason = ANY (ARRAY['REPLY_MISMATCH'::text, 'LOOKUP_FAILED'::text]))),
  CONSTRAINT "movements_called_check" CHECK ((send_count = 0) = (called_at IS NULL)),
  CONSTRAINT "movements_destination_check" CHECK (((kind = 'TRANSFER'::text) = (destination_account_id IS NOT NULL)) AND ((destination_account_id IS NULL) OR ((char_length(destination_account_id) >= 1) AND (char_length(destination_account_id) <= 255)))),
  CONSTRAINT "movements_error_code_check" CHECK ((provider_error_code IS NULL) OR ((status = 'FAILED'::text) AND (failure_reason = ANY (ARRAY['THROTTLED'::text, 'PLATFORM_BALANCE'::text, 'PROVIDER_REFUSED'::text])) AND ((char_length(provider_error_code) >= 1) AND (char_length(provider_error_code) <= 200)))),
  CONSTRAINT "movements_external_check" CHECK (((status = 'SUCCEEDED'::text) = (external_id IS NOT NULL)) AND ((external_id IS NULL) OR ((char_length(external_id) >= 1) AND (char_length(external_id) <= 255)))),
  CONSTRAINT "movements_failed_reason_check" CHECK ((status <> 'FAILED'::text) OR (failure_reason = ANY (ARRAY['NOT_FOUND'::text, 'THROTTLED'::text, 'PLATFORM_BALANCE'::text, 'PROVIDER_REFUSED'::text, 'RESOLVED_FAILED'::text, 'EXCEEDS_REMAINING'::text]))),
  CONSTRAINT "movements_failure_check" CHECK ((status = ANY (ARRAY['FAILED'::text, 'ANOMALY'::text])) = (failure_reason IS NOT NULL)),
  CONSTRAINT "movements_kind_check" CHECK (kind = ANY (ARRAY['TRANSFER'::text, 'REVERSAL'::text])),
  CONSTRAINT "movements_lookup_failures_check" CHECK (lookup_failures >= 0),
  CONSTRAINT "movements_retry_approved_check" CHECK ((retry_approved_at IS NULL) OR ((status = 'FAILED'::text) AND (failure_reason = ANY (ARRAY['PROVIDER_REFUSED'::text, 'THROTTLED'::text, 'PLATFORM_BALANCE'::text])))),
  CONSTRAINT "movements_send_count_check" CHECK (send_count >= 0),
  CONSTRAINT "movements_status_check" CHECK (status = ANY (ARRAY['CALLING'::text, 'SUCCEEDED'::text, 'FAILED'::text, 'ANOMALY'::text])),
  CONSTRAINT "movements_target_check" CHECK ((kind = 'REVERSAL'::text) = (target_movement_id IS NOT NULL))
);
CREATE INDEX "movements_calling" ON "payment"."movements" ("updated_at", "id") WHERE (status = 'CALLING'::text);
CREATE UNIQUE INDEX "movements_external" ON "payment"."movements" ("kind", "external_id") WHERE (external_id IS NOT NULL);
CREATE INDEX "movements_order" ON "payment"."movements" ("payment_order_id", "created_at");
CREATE INDEX "movements_target" ON "payment"."movements" ("target_movement_id") WHERE (target_movement_id IS NOT NULL);
CREATE UNIQUE INDEX "movements_unsettled" ON "payment"."movements" ("payment_order_id") WHERE (status = ANY (ARRAY['CALLING'::text, 'ANOMALY'::text]));
CREATE TABLE "payment"."settle_queue" (
  "payment_order_id" uuid NOT NULL,
  "seq" bigint NOT NULL DEFAULT 1,
  "due_at" timestamptz NOT NULL,
  "claimed_until" timestamptz NULL,
  "claim_token" uuid NULL,
  "attempts" integer NOT NULL DEFAULT 0,
  "last_error" text NULL,
  "failed_at" timestamptz NULL,
  PRIMARY KEY ("payment_order_id"),
  CONSTRAINT "settle_queue_payment_order_id_fkey" FOREIGN KEY ("payment_order_id") REFERENCES "payment"."payment_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "settle_queue_attempts_check" CHECK (attempts >= 0),
  CONSTRAINT "settle_queue_seq_check" CHECK (seq >= 1)
);
CREATE INDEX "settle_queue_due" ON "payment"."settle_queue" ("due_at") WHERE (failed_at IS NULL);
DROP TABLE "payment"."refund_reversals";
DROP TABLE "payment"."transfers";
