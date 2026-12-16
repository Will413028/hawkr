CREATE TABLE "seller"."media_ref_sync" (
  "ref_type" text NOT NULL,
  "ref_id" text NOT NULL,
  "seq" bigint NOT NULL DEFAULT 1,
  "synced_seq" bigint NOT NULL DEFAULT 0,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("ref_type", "ref_id")
);
CREATE INDEX "media_ref_sync_unsynced" ON "seller"."media_ref_sync" ("updated_at") WHERE (synced_seq < seq);
CREATE TABLE "seller"."retired_assets" (
  "ref_type" text NOT NULL,
  "ref_id" text NOT NULL,
  "asset_id" text NOT NULL,
  "retired_at" timestamptz NOT NULL,
  "unlinked_at" timestamptz NULL,
  PRIMARY KEY ("ref_type", "ref_id", "asset_id")
);
CREATE INDEX "retired_assets_retired_at" ON "seller"."retired_assets" ("retired_at");
