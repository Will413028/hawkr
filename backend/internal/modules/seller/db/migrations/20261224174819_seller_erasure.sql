CREATE TABLE "seller"."authority_order_prepurged_accounts" (
  "order_id" uuid NOT NULL,
  "account_id" bigint NOT NULL,
  PRIMARY KEY ("order_id", "account_id"),
  CONSTRAINT "authority_order_prepurged_accounts_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "seller"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "authority_order_prepurged_accounts_account_check" CHECK (account_id > 0)
);
