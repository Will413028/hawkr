CREATE TABLE "review"."content_takedowns" (
  "measure_id" uuid NOT NULL,
  "review_id" uuid NOT NULL,
  CONSTRAINT "content_takedowns_review_id_fkey" FOREIGN KEY ("review_id") REFERENCES "review"."reviews" ("id") ON UPDATE NO ACTION ON DELETE CASCADE
);
CREATE UNIQUE INDEX "content_takedowns_measure_review" ON "review"."content_takedowns" ("measure_id", "review_id");
CREATE UNIQUE INDEX "content_takedowns_review" ON "review"."content_takedowns" ("review_id");
