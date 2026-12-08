DELETE FROM "review"."review_images";
ALTER TABLE "review"."review_images" DROP CONSTRAINT "review_images_asset_check", ALTER COLUMN "asset_id" TYPE uuid USING "asset_id"::uuid;
DROP TABLE "review"."media_ref_sync";
DROP TABLE "review"."retired_assets";
