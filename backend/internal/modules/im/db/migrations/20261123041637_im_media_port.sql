UPDATE "im"."messages" SET "image_asset_id" = NULL, "image_object_key" = NULL, "erased_at" = now() WHERE "image_asset_id" IS NOT NULL;
ALTER TABLE "im"."messages" DROP CONSTRAINT "messages_image_check", ADD CONSTRAINT "messages_image_check" CHECK ((image_object_key IS NULL) OR (image_object_key <> ''::text)), ALTER COLUMN "image_asset_id" TYPE uuid USING "image_asset_id"::uuid;
DROP TABLE "im"."media_ref_sync";
DROP TABLE "im"."retired_assets";
