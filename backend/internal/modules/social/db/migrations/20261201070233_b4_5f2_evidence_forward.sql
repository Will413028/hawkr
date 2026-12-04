-- Modify "evidence_snapshots" table
TRUNCATE TABLE social.evidence_snapshots;
ALTER TABLE "social"."evidence_snapshots" DROP CONSTRAINT "evidence_snapshots_source_check", ADD CONSTRAINT "evidence_snapshots_content_sha256_check" CHECK (octet_length(content_sha256) = 32), DROP COLUMN "source", DROP COLUMN "source_id", DROP COLUMN "retain_until", ADD COLUMN "capture_id" uuid NOT NULL, ADD COLUMN "content_sha256" bytea NOT NULL, ADD CONSTRAINT "evidence_snapshots_capture_id_content_kind_content_id_conte_key" UNIQUE ("capture_id", "content_kind", "content_id", "content_sha256");
