-- Modify "reports" table
TRUNCATE TABLE moderation.reports, moderation.cases CASCADE;
ALTER TABLE "moderation"."reports" ADD CONSTRAINT "reports_evidence_owner_kind_check" CHECK (evidence_owner_kind = ANY (ARRAY['SOCIAL'::text, 'IM'::text, 'REVIEW'::text, 'BUYER'::text])), DROP COLUMN "snapshot_id", ADD COLUMN "evidence_owner_kind" text NOT NULL, ADD COLUMN "evidence_snapshot_id" uuid NOT NULL;
-- Drop "case_snapshots" table
DROP TABLE "moderation"."case_snapshots";
