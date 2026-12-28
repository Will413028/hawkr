CREATE TABLE "social"."match_holds" (
  "post_id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("post_id"),
  CONSTRAINT "match_holds_post_id_fkey" FOREIGN KEY ("post_id") REFERENCES "social"."posts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
DROP TABLE "social"."pending_match_reviews";
