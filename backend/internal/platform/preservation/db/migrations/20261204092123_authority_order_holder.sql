-- Modify "holds" table
ALTER TABLE "preservation"."holds" DROP CONSTRAINT "holds_holder_kind_check", ADD CONSTRAINT "holds_holder_kind_check" CHECK (holder_kind = ANY (ARRAY['MEASURE'::text, 'REPORT_CASE'::text, 'AUTHORITY_ORDER'::text]));
