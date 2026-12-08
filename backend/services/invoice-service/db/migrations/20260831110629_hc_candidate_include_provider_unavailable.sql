DROP INDEX "idx_ipa_health";
CREATE INDEX "idx_ipa_health" ON "invoice_provider_accounts" ("health_check_next_at") WHERE ((status)::text = ANY (ARRAY[('ACTIVE'::character varying)::text, ('DEGRADED'::character varying)::text, ('PROVIDER_UNAVAILABLE'::character varying)::text]));
