ALTER TABLE "discovery"."seller_scores" RENAME COLUMN "exposable_since" TO "published_at";
ALTER TABLE "discovery"."seller_scores" RENAME CONSTRAINT "seller_scores_exposable_since_not_null" TO "seller_scores_published_at_not_null";
