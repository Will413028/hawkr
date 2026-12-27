DROP INDEX "moderation"."measures_end_notice";
ALTER TABLE "moderation"."measures" DROP CONSTRAINT "measures_end_notified_check", ADD CONSTRAINT "measures_end_notified_check" CHECK ((end_notified_at IS NULL) OR (kind = ANY (ARRAY['SUSPENSION'::text, 'BUYER_RESTRICTION'::text, 'ACCOUNT_SUSPENSION'::text])));
CREATE INDEX "measures_end_notice" ON "moderation"."measures" ("ends_at", "id") WHERE ((kind = ANY (ARRAY['SUSPENSION'::text, 'BUYER_RESTRICTION'::text, 'ACCOUNT_SUSPENSION'::text])) AND (status = 'ENFORCED'::text) AND (end_notified_at IS NULL));
