ALTER TABLE "seller"."stores" ADD COLUMN "suspension_id" uuid NULL;
CREATE INDEX "stores_suspended" ON "seller"."stores" ("account_id") WHERE (suspension_id IS NOT NULL);
CREATE TABLE "seller"."restrictions" (
  "id" uuid NOT NULL,
  "account_id" bigint NOT NULL,
  "kind" text NOT NULL,
  "source_kind" text NOT NULL,
  "source_id" text NOT NULL,
  "affects_identity" boolean NOT NULL,
  "starts_at" timestamptz NOT NULL,
  "ends_at" timestamptz NULL,
  "lifted_at" timestamptz NULL,
  "legacy_basis" text NULL,
  "legacy_termination_ground" text NULL,
  "legacy_risk_ground" text NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "restrictions_source_key" UNIQUE ("source_kind", "source_id", "kind"),
  CONSTRAINT "restrictions_account_check" CHECK (account_id > 0),
  CONSTRAINT "restrictions_kind_check" CHECK (kind = ANY (ARRAY['SUSPENDED'::text, 'TERMINATED'::text])),
  CONSTRAINT "restrictions_source_id_check" CHECK (source_id <> ''::text),
  CONSTRAINT "restrictions_source_kind_check" CHECK (source_kind = 'MEASURE'::text)
);
CREATE INDEX "restrictions_account" ON "seller"."restrictions" ("account_id", "starts_at", "ends_at");
CREATE INDEX "restrictions_active_open" ON "seller"."restrictions" ("starts_at") WHERE ((lifted_at IS NULL) AND (ends_at IS NULL));
CREATE INDEX "restrictions_active_timed" ON "seller"."restrictions" ("ends_at", "starts_at") WHERE ((lifted_at IS NULL) AND (ends_at IS NOT NULL));
ALTER TABLE "seller"."measure_identities" DROP CONSTRAINT "measure_identities_pkey", DROP COLUMN "measure_id", ADD COLUMN "restriction_id" uuid NOT NULL, ADD PRIMARY KEY ("restriction_id", "kind", "hash"), ADD CONSTRAINT "measure_identities_restriction_id_fkey" FOREIGN KEY ("restriction_id") REFERENCES "seller"."restrictions" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
DROP TABLE "seller"."suspension_periods";
