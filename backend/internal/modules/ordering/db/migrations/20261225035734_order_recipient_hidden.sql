ALTER TABLE "ordering"."orders" ADD COLUMN "recipient_hidden_at" timestamptz NULL;
UPDATE "ordering"."orders" AS o SET "recipient_hidden_at" = o."buyer_deleted_at" WHERE o."buyer_deleted_at" IS NOT NULL AND o."personal_data_cleared_at" IS NULL AND o."status" IN ('COMPLETED', 'CANCELLED') AND NOT EXISTS (SELECT 1 FROM "ordering"."after_sale_cases" AS a WHERE a."order_id" = o."id" AND a."is_open");
