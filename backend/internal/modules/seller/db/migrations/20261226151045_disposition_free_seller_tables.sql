ALTER TABLE "seller"."restrictions" DROP COLUMN "legacy_basis", DROP COLUMN "legacy_termination_ground", DROP COLUMN "legacy_risk_ground", ADD COLUMN "basis" text NULL, ADD COLUMN "termination_ground" text NULL, ADD COLUMN "risk_ground" text NULL;
ALTER TABLE "seller"."store_closing_reasons" DROP COLUMN "measure_id";
ALTER TABLE "seller"."store_closure_reasons" DROP COLUMN "measure_id", ADD COLUMN "released_at" timestamptz NULL;
