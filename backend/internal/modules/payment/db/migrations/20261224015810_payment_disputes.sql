CREATE TABLE "payment"."disputes" (
  "id" uuid NOT NULL,
  "provider" text NOT NULL,
  "external_dispute_id" text NOT NULL,
  "payment_id" uuid NOT NULL,
  "external_payment_id" text NOT NULL,
  "status" text NOT NULL,
  "opened_at" timestamptz NOT NULL,
  "closed_at" timestamptz NULL,
  "fetched_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "disputes_payment_id_fkey" FOREIGN KEY ("payment_id") REFERENCES "payment"."payments" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "disputes_external_id_check" CHECK ((char_length(external_dispute_id) >= 1) AND (char_length(external_dispute_id) <= 255)),
  CONSTRAINT "disputes_external_payment_id_check" CHECK ((char_length(external_payment_id) >= 1) AND (char_length(external_payment_id) <= 255)),
  CONSTRAINT "disputes_provider_check" CHECK (provider ~ '^[a-z][a-z0-9_]{0,39}$'::text),
  CONSTRAINT "disputes_status_check" CHECK (status ~ '^[a-z][a-z0-9_]{0,63}$'::text)
);
CREATE UNIQUE INDEX "disputes_external" ON "payment"."disputes" ("provider", "external_dispute_id");
CREATE INDEX "disputes_open" ON "payment"."disputes" ("provider", "external_dispute_id") WHERE (closed_at IS NULL);
CREATE INDEX "disputes_payment" ON "payment"."disputes" ("payment_id");
