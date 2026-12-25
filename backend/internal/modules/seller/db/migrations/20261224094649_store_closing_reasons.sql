ALTER TABLE "seller"."store_closures" DROP CONSTRAINT "store_closures_closed_by_check", DROP CONSTRAINT "store_closures_measure_check", ADD CONSTRAINT "store_closures_measure_check" CHECK (('TERMINATION'::text = ANY (reasons)) = (cardinality(termination_measure_ids) > 0)), ADD CONSTRAINT "store_closures_reasons_check" CHECK ((cardinality(reasons) > 0) AND (reasons <@ ARRAY['ACCOUNT_OWNER'::text, 'TERMINATION'::text, 'ACCOUNT_DELETION'::text])), DROP COLUMN "closed_by", DROP COLUMN "closed_by_measure_id", ADD COLUMN "reasons" text[] NOT NULL, ADD COLUMN "termination_measure_ids" uuid[] NOT NULL;
ALTER TABLE "seller"."stores" DROP CONSTRAINT "stores_status_check", ADD CONSTRAINT "stores_status_check" CHECK (status = ANY (ARRAY['ACTIVE'::text, 'CLOSING'::text, 'CLOSED'::text]));
CREATE TABLE "seller"."store_closing_reasons" (
  "store_id" bigint NOT NULL,
  "kind" text NOT NULL,
  "source_id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL,
  "measure_id" uuid NULL GENERATED ALWAYS AS (
CASE
    WHEN (kind = 'TERMINATION'::text) THEN source_id
    ELSE NULL::uuid
END) STORED,
  PRIMARY KEY ("store_id", "kind", "source_id"),
  CONSTRAINT "store_closing_reasons_measure_fkey" FOREIGN KEY ("measure_id") REFERENCES "seller"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "store_closing_reasons_store_id_fkey" FOREIGN KEY ("store_id") REFERENCES "seller"."stores" ("store_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "store_closing_reasons_kind_check" CHECK (kind = ANY (ARRAY['ACCOUNT_OWNER'::text, 'TERMINATION'::text, 'ACCOUNT_DELETION'::text])),
  CONSTRAINT "store_closing_reasons_source_check" CHECK ((kind = 'TERMINATION'::text) = (source_id <> '00000000-0000-0000-0000-000000000000'::uuid))
);
