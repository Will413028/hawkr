CREATE TABLE "seller"."account_identity_hashes" (
  "source_store_id" bigint NOT NULL,
  "field" text NOT NULL,
  "key_id" text NOT NULL,
  "hash" bytea NOT NULL,
  "account_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("source_store_id", "field", "key_id", "hash"),
  CONSTRAINT "account_identity_hashes_source_store_id_fkey" FOREIGN KEY ("source_store_id") REFERENCES "seller"."stores" ("store_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "account_identity_hashes_field_check" CHECK (field = ANY (ARRAY['ID_CARD_NO'::text, 'REP_ID_CARD_NO'::text, 'TAX_ID'::text, 'BANK_ACCOUNT'::text])),
  CONSTRAINT "account_identity_hashes_hash_check" CHECK (octet_length(hash) = 32),
  CONSTRAINT "account_identity_hashes_key_check" CHECK (key_id <> ''::text)
);
CREATE INDEX "account_identity_hashes_account" ON "seller"."account_identity_hashes" ("account_id");
