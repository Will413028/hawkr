ALTER TABLE "social"."content_takedowns" RENAME COLUMN "created_at" TO "measure_created_at";
ALTER TABLE "social"."content_takedowns" RENAME CONSTRAINT "content_takedowns_created_at_not_null" TO "content_takedowns_measure_created_at_not_null";
