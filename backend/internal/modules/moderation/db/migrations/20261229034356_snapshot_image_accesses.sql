CREATE INDEX "match_reviews_evidence" ON "moderation"."match_reviews" ("evidence_snapshot_id") WHERE (evidence_snapshot_id IS NOT NULL);
CREATE INDEX "measure_contents_evidence" ON "moderation"."measure_contents" ("evidence_snapshot_id") WHERE (evidence_snapshot_id IS NOT NULL);
DROP INDEX "moderation"."report_submissions_evidence";
CREATE INDEX "report_submissions_evidence" ON "moderation"."report_submissions" ("evidence_snapshot_id", "evidence_owner_kind");
CREATE TABLE "moderation"."snapshot_image_accesses" (
  "access_id" uuid NOT NULL,
  "snapshot_owner_kind" text NOT NULL,
  "snapshot_id" uuid NOT NULL,
  "asset_id" uuid NOT NULL,
  "admin_id" bigint NOT NULL,
  "accessed_at" timestamptz NOT NULL,
  PRIMARY KEY ("access_id"),
  CONSTRAINT "snapshot_image_accesses_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "snapshot_image_accesses_owner_kind_check" CHECK (snapshot_owner_kind = ANY (ARRAY['SOCIAL'::text, 'IM'::text, 'REVIEW'::text, 'BUYER'::text, 'CATALOG'::text, 'SELLER'::text]))
);
