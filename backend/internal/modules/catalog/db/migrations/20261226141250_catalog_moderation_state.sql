CREATE TABLE "catalog"."content_takedowns" (
  "measure_id" uuid NOT NULL,
  "product_id" uuid NOT NULL,
  CONSTRAINT "content_takedowns_product_id_fkey" FOREIGN KEY ("product_id") REFERENCES "catalog"."products" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
CREATE UNIQUE INDEX "content_takedowns_measure_product" ON "catalog"."content_takedowns" ("measure_id", "product_id");
CREATE UNIQUE INDEX "content_takedowns_product" ON "catalog"."content_takedowns" ("product_id");
CREATE TABLE "catalog"."pending_match_reviews" (
  "product_id" uuid NOT NULL,
  "review_id" uuid NOT NULL,
  PRIMARY KEY ("product_id"),
  CONSTRAINT "pending_match_reviews_product_id_fkey" FOREIGN KEY ("product_id") REFERENCES "catalog"."products" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
CREATE UNIQUE INDEX "pending_match_reviews_review" ON "catalog"."pending_match_reviews" ("review_id");
