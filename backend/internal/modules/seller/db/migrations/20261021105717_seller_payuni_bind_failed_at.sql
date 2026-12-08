ALTER TABLE "seller"."payuni_registrations" ADD COLUMN "bind_failed_at" timestamptz NULL;
UPDATE "seller"."payuni_registrations" SET "bind_failed_at" = "updated_at" WHERE "bind_status" = 'FAILED';
ALTER TABLE "seller"."payuni_registrations" ADD CONSTRAINT "payuni_registrations_bind_failed_check" CHECK ((bind_status = 'FAILED'::text) = (bind_failed_at IS NOT NULL));
