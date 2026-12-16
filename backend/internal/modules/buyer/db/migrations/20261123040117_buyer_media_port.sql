UPDATE "buyer"."buyers" SET "avatar" = NULL, "avatar_asset_id" = NULL WHERE "avatar_asset_id" IS NOT NULL;
ALTER TABLE "buyer"."buyers" ALTER COLUMN "avatar_asset_id" TYPE uuid USING NULL;
DROP TABLE "buyer"."media_ref_sync";
DROP TABLE "buyer"."retired_assets";
