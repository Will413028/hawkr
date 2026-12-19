ALTER TABLE "payment"."payment_attempts" ADD CONSTRAINT "payment_attempts_lookup_failures_check" CHECK (lookup_failures >= 0), DROP COLUMN "idempotency_key", ADD COLUMN "lookup_failures" integer NOT NULL DEFAULT 0;
ALTER TABLE "payment"."payments" DROP CONSTRAINT "payments_called_check", DROP CONSTRAINT "payments_lookup_failures_check", DROP COLUMN "create_idempotency_key", DROP COLUMN "create_called_at", DROP COLUMN "create_lookup_failures";
ALTER TABLE "payment"."refunds" DROP CONSTRAINT "refunds_external_called_check", DROP CONSTRAINT "refunds_refund_called_check", DROP CONSTRAINT "refunds_refund_lookup_failures_check", DROP COLUMN "idempotency_key", DROP COLUMN "refund_called_at", DROP COLUMN "refund_lookup_failures";
CREATE TABLE "payment"."refund_attempts" (
  "id" uuid NOT NULL,
  "refund_id" uuid NOT NULL,
  "external_refund_id" text NULL,
  "called_at" timestamptz NULL,
  "lookup_failures" integer NOT NULL DEFAULT 0,
  "state" text NULL,
  "closed_at" timestamptz NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "refund_attempts_refund_id_fkey" FOREIGN KEY ("refund_id") REFERENCES "payment"."refunds" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "refund_attempts_called_check" CHECK ((external_refund_id IS NULL) OR (called_at IS NOT NULL)),
  CONSTRAINT "refund_attempts_external_id_check" CHECK ((external_refund_id IS NULL) OR ((char_length(external_refund_id) >= 1) AND (char_length(external_refund_id) <= 255))),
  CONSTRAINT "refund_attempts_lookup_failures_check" CHECK (lookup_failures >= 0),
  CONSTRAINT "refund_attempts_state_check" CHECK ((state IS NULL) OR (state = ANY (ARRAY['REFUNDING'::text, 'SUCCEEDED'::text, 'FAILED'::text]))),
  CONSTRAINT "refund_attempts_state_external_check" CHECK ((state IS NULL) OR (external_refund_id IS NOT NULL))
);
CREATE UNIQUE INDEX "refund_attempts_external" ON "payment"."refund_attempts" ("external_refund_id") WHERE (external_refund_id IS NOT NULL);
CREATE UNIQUE INDEX "refund_attempts_open" ON "payment"."refund_attempts" ("refund_id") WHERE (closed_at IS NULL);
CREATE INDEX "refund_attempts_refund" ON "payment"."refund_attempts" ("refund_id");
