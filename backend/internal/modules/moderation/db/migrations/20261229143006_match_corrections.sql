CREATE TABLE "moderation"."match_corrections" (
  "id" uuid NOT NULL,
  "entry" text NOT NULL,
  "reason" text NOT NULL,
  "match_event_id" uuid NOT NULL,
  "measure_id" uuid NULL,
  "match_review_id" uuid NULL,
  "disabled_sample_ids" uuid[] NOT NULL,
  "clearance_id" uuid NULL,
  "admin_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "match_corrections_match_review_id_fkey" FOREIGN KEY ("match_review_id") REFERENCES "moderation"."match_reviews" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "match_corrections_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "match_corrections_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "match_corrections_clearance_check" CHECK ((reason = 'WRONG_SAMPLE'::text) = (clearance_id IS NOT NULL)),
  CONSTRAINT "match_corrections_disabled_check" CHECK ((reason = 'WRONG_SAMPLE'::text) OR (cardinality(disabled_sample_ids) = 0)),
  CONSTRAINT "match_corrections_entry_check" CHECK (entry = ANY (ARRAY['REVIEW_RELEASE'::text, 'APPEAL_ACCEPTED'::text, 'REVOKE'::text])),
  CONSTRAINT "match_corrections_reason_check" CHECK (reason = ANY (ARRAY['NO_VIOLATION'::text, 'WRONG_SAMPLE'::text])),
  CONSTRAINT "match_corrections_subject_check" CHECK (num_nonnulls(measure_id, match_review_id) > 0)
);
CREATE INDEX "match_corrections_created" ON "moderation"."match_corrections" ("created_at");
CREATE INDEX "match_corrections_measure" ON "moderation"."match_corrections" ("measure_id") WHERE (measure_id IS NOT NULL);
CREATE TABLE "moderation"."match_correction_reactivations" (
  "correction_id" uuid NOT NULL,
  "admin_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("correction_id"),
  CONSTRAINT "match_correction_reactivations_correction_id_fkey" FOREIGN KEY ("correction_id") REFERENCES "moderation"."match_corrections" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "match_correction_reactivations_admin_check" CHECK (admin_id > 0)
);
CREATE INDEX "match_corrections_review" ON "moderation"."match_corrections" ("match_review_id") WHERE (match_review_id IS NOT NULL);
