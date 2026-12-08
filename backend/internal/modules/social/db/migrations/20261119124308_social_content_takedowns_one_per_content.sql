DROP INDEX "social"."content_takedowns_comment";
DROP INDEX "social"."content_takedowns_forum_entry";
DROP INDEX "social"."content_takedowns_post";
CREATE UNIQUE INDEX "content_takedowns_comment" ON "social"."content_takedowns" ("comment_id") WHERE (comment_id IS NOT NULL);
CREATE UNIQUE INDEX "content_takedowns_forum_entry" ON "social"."content_takedowns" ("forum_entry_id") WHERE (forum_entry_id IS NOT NULL);
CREATE UNIQUE INDEX "content_takedowns_post" ON "social"."content_takedowns" ("post_id") WHERE (post_id IS NOT NULL);
