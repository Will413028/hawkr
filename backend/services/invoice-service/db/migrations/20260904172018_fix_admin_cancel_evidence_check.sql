UPDATE "invoice_operations"
SET "cancel_evidence_kind" = 'PROVIDER_QUERY_71',
    "cancel_confirmed_at" = COALESCE("cancel_confirmed_at", "updated_at")
WHERE "status" = 'CANCELLED_BY_ADMIN'
  AND "cancel_confirmed_by" IS NULL
  AND "cancel_evidence_kind" IS NULL
  AND "cancel_requested_at" IS NOT NULL;

ALTER TABLE "invoice_operations" DROP CONSTRAINT "chk_invop_admin_cancel_needs_confirm", ADD CONSTRAINT "chk_invop_admin_cancel_needs_confirm" CHECK (((status)::text <> 'CANCELLED_BY_ADMIN'::text) OR (cancel_confirmed_by IS NOT NULL) OR ((COALESCE(cancel_evidence_kind, ''::character varying))::text = ANY ((ARRAY['PROVIDER_QUERY_71'::character varying, 'PROVIDER_LIST_ABSENT'::character varying])::text[])));
