ALTER TABLE "seller"."store_exposures" RENAME COLUMN "announced_at" TO "exposable_changed_at";
ALTER TABLE "seller"."store_exposures" RENAME CONSTRAINT "store_exposures_announced_check" TO "store_exposures_exposable_changed_check";
