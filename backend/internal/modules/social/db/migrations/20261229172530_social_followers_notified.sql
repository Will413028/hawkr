ALTER TABLE "social"."posts" ADD COLUMN "followers_notified_at" timestamptz NULL;
CREATE INDEX "posts_awaiting_notice" ON "social"."posts" ("published_at", "id") WHERE ((status = 'PUBLISHED'::text) AND (deleted_at IS NULL) AND (followers_notified_at IS NULL));
UPDATE "social"."posts" SET "followers_notified_at" = "published_at" WHERE "published_at" IS NOT NULL;
