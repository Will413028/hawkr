CREATE TABLE "cart"."carts" (
  "buyer_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("buyer_id"),
  CONSTRAINT "carts_buyer_id_check" CHECK (buyer_id > 0),
  CONSTRAINT "carts_updated_after_created" CHECK (updated_at >= created_at)
);
CREATE INDEX "carts_updated_at_idx" ON "cart"."carts" ("updated_at");
INSERT INTO "cart"."carts" ("buyer_id", "created_at", "updated_at") SELECT "buyer_id", min("created_at"), max("updated_at") FROM "cart"."cart_lines" GROUP BY "buyer_id";
ALTER TABLE "cart"."cart_lines" DROP CONSTRAINT "cart_lines_buyer_id_check", DROP CONSTRAINT "cart_lines_updated_after_created", DROP COLUMN "updated_at", ADD CONSTRAINT "cart_lines_buyer_fkey" FOREIGN KEY ("buyer_id") REFERENCES "cart"."carts" ("buyer_id") ON UPDATE NO ACTION ON DELETE CASCADE;
