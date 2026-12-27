CREATE INDEX "cases_by_due" ON "moderation"."cases" ("due_at", "id");
CREATE INDEX "measures_active_buyer" ON "moderation"."measures" ("buyer_id" DESC) WHERE ((status = 'ENFORCED'::text) AND (kind = ANY (ARRAY['BUYER_RESTRICTION'::text, 'ACCOUNT_SUSPENSION'::text])));
CREATE INDEX "reports_by_time" ON "moderation"."reports" ("created_at" DESC, "id" DESC);
