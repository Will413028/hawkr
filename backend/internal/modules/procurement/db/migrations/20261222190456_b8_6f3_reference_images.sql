ALTER TABLE "procurement"."request_revisions" ADD CONSTRAINT "request_revisions_reference_images_check" CHECK (cardinality(reference_image_ids) <= 3), ADD COLUMN "reference_image_ids" uuid[] NOT NULL DEFAULT '{}';
CREATE TABLE "procurement"."request_reference_images" (
  "id" uuid NOT NULL,
  "request_id" uuid NOT NULL,
  "asset_id" uuid NOT NULL,
  "object_key" text NOT NULL,
  "upload_digest" bytea NOT NULL,
  "created_at" timestamptz NOT NULL,
  "deleted_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "request_reference_images_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "procurement"."requests" ("id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "request_reference_images_asset_check" CHECK (asset_id <> '00000000-0000-0000-0000-000000000000'::uuid),
  CONSTRAINT "request_reference_images_digest_check" CHECK (octet_length(upload_digest) = 32),
  CONSTRAINT "request_reference_images_key_check" CHECK (object_key <> ''::text)
);
CREATE UNIQUE INDEX "request_reference_images_asset" ON "procurement"."request_reference_images" ("asset_id");
CREATE INDEX "request_reference_images_request" ON "procurement"."request_reference_images" ("request_id");
