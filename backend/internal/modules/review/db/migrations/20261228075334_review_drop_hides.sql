DROP INDEX "review"."content_takedowns_measure_review";
DROP INDEX "review"."content_takedowns_review";
ALTER TABLE "review"."content_takedowns" ADD CONSTRAINT "content_takedowns_kind_check" CHECK (content_kind = ANY (ARRAY['REVIEW'::text, 'REVIEW_REPLY'::text])), ADD COLUMN "content_kind" text NOT NULL;
CREATE UNIQUE INDEX "content_takedowns_measure_review" ON "review"."content_takedowns" ("measure_id", "review_id", "content_kind");
CREATE UNIQUE INDEX "content_takedowns_review" ON "review"."content_takedowns" ("review_id", "content_kind");
DROP TABLE "review"."hides";
