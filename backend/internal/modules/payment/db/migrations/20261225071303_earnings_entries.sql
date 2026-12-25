CREATE TABLE "payment"."earnings_entries" (
  "id" uuid NOT NULL,
  "payment_order_id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "source_kind" text NOT NULL,
  "source_id" uuid NOT NULL,
  "seq" integer NOT NULL,
  "entry_kind" text NOT NULL,
  "currency" text NOT NULL,
  "gross" bigint NOT NULL,
  "fee" bigint NOT NULL,
  "net" bigint NOT NULL,
  "occurred_at" timestamptz NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "earnings_entries_order_fk" FOREIGN KEY ("payment_order_id", "currency") REFERENCES "payment"."payment_orders" ("id", "settlement_currency") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "earnings_entries_amount_check" CHECK ((net = (gross - fee)) AND ((source_kind = 'CAPTURE'::text) OR (fee = 0))),
  CONSTRAINT "earnings_entries_kind_check" CHECK (entry_kind = ANY (ARRAY['ORIGINAL'::text, 'ADJUSTMENT'::text, 'REVERSAL'::text])),
  CONSTRAINT "earnings_entries_seq_check" CHECK ((seq >= 1) AND ((seq = 1) = (entry_kind = 'ORIGINAL'::text))),
  CONSTRAINT "earnings_entries_source_kind_check" CHECK (source_kind = ANY (ARRAY['CAPTURE'::text, 'REFUND'::text, 'DISPUTE'::text, 'PLATFORM'::text])),
  CONSTRAINT "earnings_entries_store_check" CHECK (store_id > 0)
);
CREATE UNIQUE INDEX "earnings_entries_source" ON "payment"."earnings_entries" ("payment_order_id", "source_kind", "source_id", "seq");
CREATE INDEX "earnings_entries_store" ON "payment"."earnings_entries" ("store_id", "created_at", "id");
