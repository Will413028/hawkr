DROP INDEX "seller"."suspensions_admin_active";
ALTER TABLE "seller"."suspensions" ADD COLUMN "account_id" bigint NULL;
UPDATE "seller"."suspensions" AS s SET "account_id" = st."account_id" FROM "seller"."stores" AS st WHERE st."store_id" = s."store_id";
ALTER TABLE "seller"."suspensions" ALTER COLUMN "account_id" SET NOT NULL;
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM "seller"."suspensions"
        WHERE "source" = 'ADMIN' AND "lifted_at" IS NULL
        GROUP BY "account_id" HAVING count(*) > 1
    ) THEN
        RAISE EXCEPTION 'an account has two active admin suspensions; lift the extra one before applying this migration';
    END IF;
END $$;
CREATE UNIQUE INDEX "suspensions_admin_active" ON "seller"."suspensions" ("account_id") WHERE ((source = 'ADMIN'::text) AND (lifted_at IS NULL));
CREATE INDEX "suspensions_account" ON "seller"."suspensions" ("account_id", "suspended_at" DESC, "suspension_id" DESC);
DROP INDEX "seller"."suspensions_store";
CREATE INDEX "suspensions_store" ON "seller"."suspensions" ("store_id");
