DROP INDEX "buyer"."buyers_current";
CREATE UNIQUE INDEX "buyers_account" ON "buyer"."buyers" ("account_id");
