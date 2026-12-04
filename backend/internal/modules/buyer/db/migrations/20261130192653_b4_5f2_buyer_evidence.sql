CREATE TABLE "buyer"."evidence_snapshots" (
  "id" uuid NOT NULL,
  "capture_id" uuid NOT NULL,
  "content_kind" text NOT NULL,
  "content_id" bigint NOT NULL,
  "buyer_id" bigint NOT NULL,
  "captured_at" timestamptz NOT NULL,
  "content" jsonb NOT NULL,
  "content_sha256" bytea NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "evidence_snapshots_capture_id_content_kind_content_id_content_sha256_key" UNIQUE ("capture_id", "content_kind", "content_id", "content_sha256"),
  CONSTRAINT "evidence_snapshots_buyer_check" CHECK ((buyer_id > 0) AND (content_id = buyer_id)),
  CONSTRAINT "evidence_snapshots_content_check" CHECK (jsonb_typeof(content) = 'object'::text),
  CONSTRAINT "evidence_snapshots_content_sha256_check" CHECK (octet_length(content_sha256) = 32),
  CONSTRAINT "evidence_snapshots_kind_check" CHECK (content_kind = 'BUYER'::text)
);
CREATE INDEX "evidence_snapshots_buyer" ON "buyer"."evidence_snapshots" ("buyer_id", "id");
