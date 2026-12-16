ALTER TABLE "seller"."case_referrals" RENAME COLUMN "referred_at" TO "recorded_at";
ALTER TABLE "seller"."case_referrals" RENAME COLUMN "admin_id" TO "recorded_by_admin_id";
ALTER TABLE "seller"."case_referrals" RENAME CONSTRAINT "case_referrals_referred_at_not_null" TO "case_referrals_recorded_at_not_null";
ALTER TABLE "seller"."case_referrals" RENAME CONSTRAINT "case_referrals_admin_id_not_null" TO "case_referrals_recorded_by_admin_id_not_null";
ALTER TABLE "seller"."case_referrals"
  ADD COLUMN "outcome" text NOT NULL DEFAULT 'REFERRED',
  ALTER COLUMN "channel" DROP NOT NULL,
  ADD COLUMN "follow_up_on" date NULL,
  ADD COLUMN "waiver_reason" text NULL;
ALTER TABLE "seller"."case_referrals" ALTER COLUMN "outcome" DROP DEFAULT;
ALTER TABLE "seller"."case_referrals"
  ADD CONSTRAINT "case_referrals_outcome_check" CHECK (((((outcome = 'REFERRED'::text) AND (channel IS NOT NULL) AND (waiver_reason IS NULL)) OR ((outcome = 'WAIVED'::text) AND (channel IS NULL) AND (reference_no IS NULL) AND (follow_up_on IS NULL) AND ((char_length(waiver_reason) >= 1) AND (char_length(waiver_reason) <= 2000))))) IS TRUE),
  ADD CONSTRAINT "case_referrals_outcome_key" UNIQUE ("case_id", "outcome");
CREATE TABLE "seller"."case_referral_replies" (
  "id" uuid NOT NULL,
  "case_id" uuid NOT NULL,
  "outcome" text NOT NULL DEFAULT 'REFERRED',
  "body" text NOT NULL,
  "received_on" date NOT NULL,
  "recorded_by_admin_id" bigint NOT NULL,
  "recorded_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "case_referral_replies_referral_fkey" FOREIGN KEY ("case_id", "outcome") REFERENCES "seller"."case_referrals" ("case_id", "outcome") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "case_referral_replies_admin_check" CHECK (recorded_by_admin_id > 0),
  CONSTRAINT "case_referral_replies_body_check" CHECK ((char_length(body) >= 1) AND (char_length(body) <= 2000)),
  CONSTRAINT "case_referral_replies_outcome_check" CHECK (outcome = 'REFERRED'::text)
);
CREATE INDEX "case_referral_replies_case" ON "seller"."case_referral_replies" ("case_id", "recorded_at", "id");
