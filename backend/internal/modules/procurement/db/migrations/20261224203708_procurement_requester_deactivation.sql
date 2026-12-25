ALTER TABLE "procurement"."request_reference_images" ADD COLUMN "public_withdrawn" boolean NOT NULL DEFAULT false;
ALTER TABLE "procurement"."rfq_publications" ADD COLUMN "requester_deactivated_at" timestamptz NULL;
