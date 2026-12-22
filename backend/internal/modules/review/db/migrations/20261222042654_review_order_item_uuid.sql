DELETE FROM "review"."reviews";
ALTER TABLE "review"."reviews" DROP CONSTRAINT "reviews_item_image_key_check", DROP CONSTRAINT "reviews_order_item_check", ADD CONSTRAINT "reviews_order_item_check" CHECK (order_item_id <> '00000000-0000-0000-0000-000000000000'::uuid), ALTER COLUMN "order_item_id" TYPE uuid USING NULL, DROP COLUMN "item_image_key";
