ALTER TABLE "content"."banners" ADD COLUMN "preview_image_asset_id" text NOT NULL, ADD COLUMN "popup_image_asset_id" text NOT NULL;
ALTER TABLE "content"."recipes" ADD COLUMN "image_asset_id" text NOT NULL;
CREATE TABLE "content"."media_ref_sync" (
  "ref_type" text NOT NULL,
  "ref_id" text NOT NULL,
  "seq" bigint NOT NULL DEFAULT 1,
  "synced_seq" bigint NOT NULL DEFAULT 0,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("ref_type", "ref_id")
);
CREATE INDEX "media_ref_sync_unsynced" ON "content"."media_ref_sync" ("updated_at") WHERE (synced_seq < seq);
CREATE TABLE "content"."retired_assets" (
  "ref_type" text NOT NULL,
  "ref_id" text NOT NULL,
  "asset_id" text NOT NULL,
  "retired_at" timestamptz NOT NULL,
  "unlinked_at" timestamptz NULL,
  PRIMARY KEY ("ref_type", "ref_id", "asset_id")
);
CREATE INDEX "retired_assets_retired_at" ON "content"."retired_assets" ("retired_at");
