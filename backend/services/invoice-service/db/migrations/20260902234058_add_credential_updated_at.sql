ALTER TABLE "invoice_provider_accounts" ADD COLUMN "credential_updated_at" timestamptz NULL;
UPDATE "invoice_provider_accounts"
   SET "credential_updated_at" = "created_at"
 WHERE "credential_updated_at" IS NULL;
