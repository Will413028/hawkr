CREATE TABLE "seller"."authority_order_missing_evidence" (
  "order_id" uuid NOT NULL,
  "product_id" uuid NOT NULL,
  PRIMARY KEY ("order_id", "product_id"),
  CONSTRAINT "authority_order_missing_evidence_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "seller"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
