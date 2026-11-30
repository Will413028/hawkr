-- Create "evidence_snapshots" table
CREATE TABLE "social"."evidence_snapshots" (
  "id" uuid NOT NULL,
  "source" text NOT NULL,
  "source_id" uuid NOT NULL,
  "content_kind" text NOT NULL,
  "content_id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "author_kind" text NOT NULL,
  "author_id" bigint NOT NULL,
  "captured_at" timestamptz NOT NULL,
  "content" jsonb NOT NULL,
  "retain_until" timestamptz NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "evidence_snapshots_source_source_id_content_kind_content_id_key" UNIQUE ("source", "source_id", "content_kind", "content_id"),
  CONSTRAINT "evidence_snapshots_author_check" CHECK ((author_kind = ANY (ARRAY['BUYER'::text, 'STORE'::text])) AND (author_id > 0)),
  CONSTRAINT "evidence_snapshots_content_check" CHECK (jsonb_typeof(content) = 'object'::text),
  CONSTRAINT "evidence_snapshots_kind_check" CHECK (content_kind = ANY (ARRAY['POST'::text, 'COMMENT'::text, 'FORUM_ENTRY'::text])),
  CONSTRAINT "evidence_snapshots_source_check" CHECK (source = ANY (ARRAY['MEASURE'::text, 'REPORT'::text])),
  CONSTRAINT "evidence_snapshots_store_check" CHECK (store_id > 0)
);
-- Create index "evidence_snapshots_author" to table: "evidence_snapshots"
CREATE INDEX "evidence_snapshots_author" ON "social"."evidence_snapshots" ("author_kind", "author_id");
-- Create index "evidence_snapshots_retain_idx" to table: "evidence_snapshots"
CREATE INDEX "evidence_snapshots_retain_idx" ON "social"."evidence_snapshots" ("retain_until", "id") WHERE (retain_until IS NOT NULL);
