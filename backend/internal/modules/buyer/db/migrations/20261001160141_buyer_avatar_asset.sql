ALTER TABLE "buyer"."buyers" ADD COLUMN "avatar_asset_id" text NULL;
UPDATE "buyer"."buyers" SET "avatar" = NULL WHERE "avatar" IS NOT NULL AND "avatar_asset_id" IS NULL;
ALTER TABLE "buyer"."buyers" ADD CONSTRAINT "buyers_avatar_asset_check" CHECK ((avatar IS NULL) = (avatar_asset_id IS NULL));
