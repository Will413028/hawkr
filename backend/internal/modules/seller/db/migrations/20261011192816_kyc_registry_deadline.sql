ALTER TABLE "seller"."kyc_registration_checks" ADD COLUMN "deadline_at" timestamptz NULL;
UPDATE "seller"."kyc_registration_checks" SET "deadline_at" = "requested_at" + interval '15 minutes';
ALTER TABLE "seller"."kyc_registration_checks" ALTER COLUMN "deadline_at" SET NOT NULL, ADD CONSTRAINT "kyc_registration_checks_deadline_check" CHECK (deadline_at > requested_at);
CREATE INDEX "kyc_registration_checks_pending" ON "seller"."kyc_registration_checks" ("deadline_at") WHERE (outcome = 'PENDING'::text);
