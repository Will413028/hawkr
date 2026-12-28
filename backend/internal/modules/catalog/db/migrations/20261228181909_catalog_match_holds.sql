CREATE TABLE "catalog"."match_holds" (
  "product_id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("product_id"),
  CONSTRAINT "match_holds_product_id_fkey" FOREIGN KEY ("product_id") REFERENCES "catalog"."products" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
DROP TABLE "catalog"."pending_match_reviews";
