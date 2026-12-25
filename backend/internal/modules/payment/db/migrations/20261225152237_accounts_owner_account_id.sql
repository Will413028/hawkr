ALTER TABLE "payment"."accounts" ADD CONSTRAINT "accounts_owner_account_id_check" CHECK (owner_account_id > 0), ADD COLUMN "owner_account_id" bigint NOT NULL;
