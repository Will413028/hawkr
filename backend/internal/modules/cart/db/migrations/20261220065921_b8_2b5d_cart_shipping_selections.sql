CREATE TABLE "cart"."cart_shipping_selections" (
  "buyer_id" bigint NOT NULL,
  "store_id" bigint NOT NULL,
  "option_id" bigint NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("buyer_id", "store_id"),
  CONSTRAINT "cart_shipping_selections_buyer_fkey" FOREIGN KEY ("buyer_id") REFERENCES "cart"."carts" ("buyer_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "cart_shipping_selections_option_check" CHECK ((option_id IS NULL) OR (option_id > 0)),
  CONSTRAINT "cart_shipping_selections_store_check" CHECK (store_id > 0)
);
