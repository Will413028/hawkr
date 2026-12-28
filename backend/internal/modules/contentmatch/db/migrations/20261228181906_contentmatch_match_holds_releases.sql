CREATE INDEX "bank_entries_root" ON "contentmatch"."bank_entries" ("root_measure_id");
ALTER TABLE "contentmatch"."match_events" ADD COLUMN "content_identity" text NOT NULL;
CREATE TABLE "contentmatch"."match_releases" (
  "content_kind" text NOT NULL,
  "content_id" uuid NOT NULL,
  "content_identity" text NOT NULL,
  "root_measure_id" uuid NOT NULL,
  PRIMARY KEY ("content_kind", "content_id", "content_identity", "root_measure_id"),
  CONSTRAINT "match_releases_kind_check" CHECK (content_kind = ANY (ARRAY['PRODUCT'::text, 'POST'::text]))
);
CREATE INDEX "match_releases_root" ON "contentmatch"."match_releases" ("root_measure_id");
