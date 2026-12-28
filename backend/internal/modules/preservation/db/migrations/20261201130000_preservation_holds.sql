CREATE SCHEMA "preservation";
CREATE TABLE "preservation"."holds" (
  "owner_module" text NOT NULL,
  "snapshot_id" uuid NOT NULL,
  "holder_kind" text NOT NULL,
  "holder_id" uuid NOT NULL,
  "until" timestamptz NULL,
  "placed_at" timestamptz NOT NULL,
  PRIMARY KEY ("owner_module", "snapshot_id", "holder_kind", "holder_id"),
  CONSTRAINT "holds_holder_kind_check" CHECK (holder_kind = ANY (ARRAY['MEASURE'::text, 'REPORT_CASE'::text])),
  CONSTRAINT "holds_owner_module_check" CHECK (owner_module = ANY (ARRAY['social'::text, 'im'::text, 'review'::text, 'buyer'::text, 'catalog'::text]))
);
CREATE INDEX "holds_by_holder" ON "preservation"."holds" ("owner_module", "holder_kind", "holder_id");
