ALTER TABLE "buyer"."buyers" ADD COLUMN "erasable_at" timestamptz NULL;
UPDATE "buyer"."buyers" SET "erasable_at" = "pii_cleared_at" WHERE "pii_cleared_at" IS NOT NULL;
ALTER TABLE "buyer"."buyers" DROP CONSTRAINT "buyers_pii_cleared_check", ADD CONSTRAINT "buyers_pii_cleared_check" CHECK ((erasable_at IS NOT NULL) OR (pii_cleared_at IS NULL)), ADD CONSTRAINT "buyers_erasable_check" CHECK ((status = 'CLOSED'::text) OR (erasable_at IS NULL));
CREATE INDEX "buyers_erasure_backlog" ON "buyer"."buyers" ("buyer_id") WHERE ((erasable_at IS NOT NULL) AND (pii_cleared_at IS NULL));
