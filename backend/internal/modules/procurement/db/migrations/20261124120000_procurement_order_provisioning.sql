ALTER TABLE "procurement"."buyer_quote_acceptances" ADD COLUMN "order_ref" bigint NOT NULL GENERATED ALWAYS AS IDENTITY, ADD COLUMN "order_job_id" bigint NULL, ADD CONSTRAINT "buyer_quote_acceptances_order_ref_key" UNIQUE ("order_ref");

CREATE INDEX "buyer_quote_acceptances_creating" ON "procurement"."buyer_quote_acceptances" ("id") WHERE (order_provisioning_state = 'CREATING_ORDER'::text);
