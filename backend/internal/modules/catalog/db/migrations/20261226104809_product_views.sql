CREATE TABLE "catalog"."product_views" (
  "store_id" bigint NOT NULL,
  "view_day" date NOT NULL,
  "product_id" uuid NOT NULL,
  "viewer_key" bytea NOT NULL,
  PRIMARY KEY ("store_id", "view_day", "product_id", "viewer_key"),
  CONSTRAINT "product_views_viewer_key_check" CHECK (octet_length(viewer_key) = 32)
);
CREATE INDEX "product_views_day" ON "catalog"."product_views" ("view_day");
