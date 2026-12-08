DELETE FROM "content"."banners";
ALTER TABLE "content"."banners" ALTER COLUMN "preview_image_asset_id" TYPE uuid USING "preview_image_asset_id"::uuid, ALTER COLUMN "popup_image_asset_id" TYPE uuid USING "popup_image_asset_id"::uuid;
DROP TABLE "content"."media_ref_sync";
DROP TABLE "content"."retired_assets";
