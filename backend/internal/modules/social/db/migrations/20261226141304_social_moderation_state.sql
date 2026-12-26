CREATE TABLE "social"."pending_match_reviews" (
  "post_id" uuid NOT NULL,
  "review_id" uuid NOT NULL,
  PRIMARY KEY ("post_id"),
  CONSTRAINT "pending_match_reviews_post_id_fkey" FOREIGN KEY ("post_id") REFERENCES "social"."posts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
CREATE UNIQUE INDEX "pending_match_reviews_review" ON "social"."pending_match_reviews" ("review_id");
