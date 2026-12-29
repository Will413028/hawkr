ALTER TABLE "moderation"."measure_contents" ADD COLUMN "images_chosen_at" timestamptz NULL;
UPDATE "moderation"."measure_contents" c SET "images_chosen_at" = m."created_at" FROM "moderation"."measures" m WHERE m."id" = c."measure_id" AND c."violating_asset_ids" IS NOT NULL;
ALTER TABLE "moderation"."measure_contents" ADD CONSTRAINT "measure_contents_images_chosen_check" CHECK ((violating_asset_ids IS NULL) = (images_chosen_at IS NULL));
