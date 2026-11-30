-- Create "evidence_snapshots" table
CREATE TABLE "catalog"."evidence_snapshots" (
  "id" uuid NOT NULL,
  "source" text NOT NULL,
  "source_id" uuid NOT NULL,
  "product_id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "captured_at" timestamptz NOT NULL,
  "content_version" bigint NOT NULL,
  "content" jsonb NOT NULL,
  "retain_until" timestamptz NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "evidence_snapshots_source_source_id_product_id_key" UNIQUE ("source", "source_id", "product_id"),
  CONSTRAINT "evidence_snapshots_product_id_fkey" FOREIGN KEY ("product_id") REFERENCES "catalog"."products" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "evidence_snapshots_content_check" CHECK (jsonb_typeof(content) = 'object'::text),
  CONSTRAINT "evidence_snapshots_content_version_check" CHECK (content_version >= 1),
  CONSTRAINT "evidence_snapshots_source_check" CHECK (source = ANY (ARRAY['MEASURE'::text, 'AUTHORITY_ORDER'::text])),
  CONSTRAINT "evidence_snapshots_store_check" CHECK (store_id > 0)
);
-- Create index "evidence_snapshots_retain_idx" to table: "evidence_snapshots"
CREATE INDEX "evidence_snapshots_retain_idx" ON "catalog"."evidence_snapshots" ("retain_until", "id") WHERE (retain_until IS NOT NULL);
