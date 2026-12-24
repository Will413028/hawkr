ALTER TABLE "seller"."store_closures" DROP CONSTRAINT "store_closures_measure_check", DROP CONSTRAINT "store_closures_reasons_check", DROP COLUMN "reasons", DROP COLUMN "termination_measure_ids";
CREATE TABLE "seller"."store_closure_reasons" (
  "store_id" bigint NOT NULL,
  "closed_at" timestamptz NOT NULL,
  "kind" text NOT NULL,
  "source_id" uuid NOT NULL,
  "requested_at" timestamptz NOT NULL,
  "measure_id" uuid NULL GENERATED ALWAYS AS (
CASE
    WHEN (kind = 'TERMINATION'::text) THEN source_id
    ELSE NULL::uuid
END) STORED,
  "cancel_unshipped_orders" boolean NOT NULL,
  PRIMARY KEY ("store_id", "closed_at", "kind", "source_id"),
  CONSTRAINT "store_closure_reasons_closure_fkey" FOREIGN KEY ("store_id", "closed_at") REFERENCES "seller"."store_closures" ("store_id", "closed_at") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "store_closure_reasons_measure_fkey" FOREIGN KEY ("measure_id") REFERENCES "seller"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "store_closure_reasons_cancel_check" CHECK ((kind = 'TERMINATION'::text) OR (NOT cancel_unshipped_orders)),
  CONSTRAINT "store_closure_reasons_kind_check" CHECK (kind = ANY (ARRAY['ACCOUNT_OWNER'::text, 'TERMINATION'::text, 'ACCOUNT_DELETION'::text])),
  CONSTRAINT "store_closure_reasons_source_check" CHECK ((kind = 'TERMINATION'::text) = (source_id <> '00000000-0000-0000-0000-000000000000'::uuid))
);
