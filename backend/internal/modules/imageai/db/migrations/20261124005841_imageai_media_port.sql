ALTER TABLE "imageai"."styles" ALTER COLUMN "thumbnail_asset_id" DROP NOT NULL, ALTER COLUMN "thumbnail_asset_id" DROP DEFAULT;
DELETE FROM "imageai"."styles" WHERE NOT "is_default";
UPDATE "imageai"."styles" SET "thumbnail_key" = '', "thumbnail_asset_id" = NULL;
ALTER TABLE "imageai"."styles" ALTER COLUMN "thumbnail_asset_id" TYPE uuid USING "thumbnail_asset_id"::uuid;
DROP TABLE "imageai"."media_ref_sync";
DROP TABLE "imageai"."retired_assets";
