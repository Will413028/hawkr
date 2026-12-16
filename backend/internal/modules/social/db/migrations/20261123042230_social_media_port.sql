UPDATE "social"."posts" SET "image_key" = NULL, "image_asset_id" = NULL WHERE "image_asset_id" IS NOT NULL;
ALTER TABLE "social"."posts" ALTER COLUMN "image_asset_id" TYPE uuid USING "image_asset_id"::uuid;
DROP TABLE "social"."media_ref_sync";
DROP TABLE "social"."retired_assets";
