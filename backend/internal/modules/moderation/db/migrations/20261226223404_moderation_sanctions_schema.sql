CREATE TABLE "moderation"."authority_order_hold_extensions" (
  "order_id" uuid NOT NULL,
  "seq" smallint NOT NULL,
  "from_until" timestamptz NOT NULL,
  "to_until" timestamptz NOT NULL,
  "cause" text NOT NULL,
  "reason" text NULL,
  "admin_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("order_id", "seq"),
  CONSTRAINT "authority_order_hold_extensions_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "authority_order_hold_extensions_cause_check" CHECK ((((cause = 'ADMIN'::text) AND ((char_length(reason) >= 1) AND (char_length(reason) <= 2000))) OR ((cause = 'DATA_PROVIDED'::text) AND (reason IS NULL))) IS TRUE),
  CONSTRAINT "authority_order_hold_extensions_order_check" CHECK ((to_until > from_until) AND (seq >= 1))
);
CREATE TABLE "moderation"."authority_order_missing_evidence" (
  "order_id" uuid NOT NULL,
  "product_id" uuid NOT NULL,
  PRIMARY KEY ("order_id", "product_id")
);
CREATE TABLE "moderation"."authority_order_prepurged_accounts" (
  "order_id" uuid NOT NULL,
  "account_id" bigint NOT NULL,
  PRIMARY KEY ("order_id", "account_id"),
  CONSTRAINT "authority_order_prepurged_accounts_account_check" CHECK (account_id > 0)
);
CREATE TABLE "moderation"."authority_order_prepurged_stores" (
  "order_id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  PRIMARY KEY ("order_id", "store_id")
);
CREATE TABLE "moderation"."authority_order_targets" (
  "order_id" uuid NOT NULL,
  "position" smallint NOT NULL,
  "account_id" bigint NOT NULL,
  "store_id" bigint NULL,
  "product_ids" uuid[] NOT NULL DEFAULT '{}',
  "notice" text NULL,
  "notified_at" timestamptz NULL,
  "notice_note" text NULL,
  "recheck_on" date NULL,
  "notice_recorded_at" timestamptz NULL,
  "notice_recorded_by_admin_id" bigint NULL,
  "prev_position" smallint NULL GENERATED ALWAYS AS (
CASE
    WHEN ("position" > 0) THEN ("position" - 1)
    ELSE NULL::integer
END) STORED,
  PRIMARY KEY ("order_id", "position"),
  CONSTRAINT "authority_order_targets_prev_fkey" FOREIGN KEY ("order_id", "prev_position") REFERENCES "moderation"."authority_order_targets" ("order_id", "position") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "authority_order_targets_account_check" CHECK (account_id > 0),
  CONSTRAINT "authority_order_targets_note_check" CHECK ((notice_note IS NULL) OR ((char_length(notice_note) >= 1) AND (char_length(notice_note) <= 2000))),
  CONSTRAINT "authority_order_targets_notice_check" CHECK ((((notice IS NULL) AND (notified_at IS NULL) AND (notice_note IS NULL) AND (recheck_on IS NULL) AND (notice_recorded_at IS NULL) AND (notice_recorded_by_admin_id IS NULL)) OR ((notice = 'NOTIFIED'::text) AND (notified_at IS NOT NULL) AND (recheck_on IS NULL) AND (notice_recorded_at IS NOT NULL) AND (notice_recorded_by_admin_id > 0)) OR ((notice = 'WITHHELD'::text) AND (notified_at IS NULL) AND (recheck_on IS NOT NULL) AND (notice_recorded_at IS NOT NULL) AND (notice_recorded_by_admin_id > 0)) OR ((notice = 'MEASURE_IS_NOTICE'::text) AND (notified_at IS NULL) AND (recheck_on IS NULL) AND (notice_recorded_at IS NOT NULL) AND (notice_recorded_by_admin_id > 0))) IS TRUE),
  CONSTRAINT "authority_order_targets_position_check" CHECK (("position" >= 0) AND ("position" <= 19)),
  CONSTRAINT "authority_order_targets_products_check" CHECK (cardinality(product_ids) <= 50)
);
CREATE INDEX "authority_order_targets_account" ON "moderation"."authority_order_targets" ("account_id", "order_id");
CREATE UNIQUE INDEX "authority_order_targets_unique" ON "moderation"."authority_order_targets" ("order_id", "account_id", "store_id") NULLS NOT DISTINCT;
CREATE INDEX "authority_order_targets_withheld" ON "moderation"."authority_order_targets" ("recheck_on", "order_id", "position") WHERE (notice = 'WITHHELD'::text);
CREATE TABLE "moderation"."authority_orders" (
  "id" uuid NOT NULL,
  "agency" text NOT NULL,
  "document_no" text NOT NULL,
  "received_at" timestamptz NOT NULL,
  "kind" text NOT NULL,
  "summary" text NOT NULL,
  "due_at" timestamptz NOT NULL,
  "hold_until" timestamptz NOT NULL,
  "registered_at" timestamptz NOT NULL,
  "registered_by_admin_id" bigint NOT NULL,
  "completed_at" timestamptz NULL,
  "completed_by_admin_id" bigint NULL,
  "resolution_summary" text NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "request_id" uuid NULL,
  "request_hash" bytea NULL,
  "revoked_at" timestamptz NULL,
  "revoked_by_admin_id" bigint NULL,
  "revoke_reason" text NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "authority_orders_request_key" UNIQUE ("registered_by_admin_id", "request_id"),
  CONSTRAINT "authority_orders_admin_check" CHECK (registered_by_admin_id > 0),
  CONSTRAINT "authority_orders_complete_check" CHECK ((((completed_at IS NULL) AND (completed_by_admin_id IS NULL) AND (resolution_summary IS NULL)) OR ((completed_at >= registered_at) AND (completed_by_admin_id > 0) AND ((char_length(resolution_summary) >= 1) AND (char_length(resolution_summary) <= 4000)))) IS TRUE),
  CONSTRAINT "authority_orders_kind_check" CHECK (kind = ANY (ARRAY['RESTRICT_PRODUCT'::text, 'DATA_REQUEST'::text, 'SUSPEND_ACCOUNT'::text, 'OTHER'::text])),
  CONSTRAINT "authority_orders_request_check" CHECK ((request_id IS NULL) = (request_hash IS NULL)),
  CONSTRAINT "authority_orders_revoke_check" CHECK ((((revoked_at IS NULL) AND (revoked_by_admin_id IS NULL) AND (revoke_reason IS NULL)) OR ((revoked_at >= registered_at) AND (revoked_by_admin_id > 0) AND ((char_length(revoke_reason) >= 1) AND (char_length(revoke_reason) <= 2000)))) IS TRUE),
  CONSTRAINT "authority_orders_revoke_reason_text_check" CHECK (revoke_reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text),
  CONSTRAINT "authority_orders_terminal_check" CHECK ((completed_at IS NULL) OR (revoked_at IS NULL)),
  CONSTRAINT "authority_orders_text_check" CHECK (((char_length(agency) >= 1) AND (char_length(agency) <= 100)) AND ((char_length(document_no) >= 1) AND (char_length(document_no) <= 100)) AND ((char_length(summary) >= 1) AND (char_length(summary) <= 4000))),
  CONSTRAINT "authority_orders_times_check" CHECK ((registered_at >= received_at) AND (due_at > received_at) AND (hold_until > received_at)),
  CONSTRAINT "authority_orders_version_check" CHECK (version >= 1)
);
CREATE INDEX "authority_orders_open_due" ON "moderation"."authority_orders" ("due_at", "id") WHERE ((completed_at IS NULL) AND (revoked_at IS NULL));
CREATE INDEX "authority_orders_received" ON "moderation"."authority_orders" ("received_at" DESC, "id" DESC);
CREATE TABLE "moderation"."authority_target_notice_history" (
  "order_id" uuid NOT NULL,
  "position" smallint NOT NULL,
  "seq" smallint NOT NULL,
  "notice" text NOT NULL,
  "notice_note" text NULL,
  "recheck_on" date NOT NULL,
  "recorded_at" timestamptz NOT NULL,
  "recorded_by_admin_id" bigint NOT NULL,
  "replaced_at" timestamptz NOT NULL,
  "replaced_by_admin_id" bigint NOT NULL,
  PRIMARY KEY ("order_id", "position", "seq"),
  CONSTRAINT "authority_target_notice_history_admin_check" CHECK ((recorded_by_admin_id > 0) AND (replaced_by_admin_id > 0)),
  CONSTRAINT "authority_target_notice_history_notice_check" CHECK ((notice = 'WITHHELD'::text) AND (seq >= 1) AND (replaced_at >= recorded_at))
);
CREATE TABLE "moderation"."case_inquiries" (
  "id" uuid NOT NULL,
  "case_id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "kind" text NOT NULL,
  "message" text NOT NULL,
  "created_at" timestamptz NOT NULL,
  "created_by_admin_id" bigint NOT NULL,
  "due_at" timestamptz NOT NULL,
  "request_id" uuid NULL,
  "request_hash" bytea NULL,
  "reply_body" text NULL,
  "reply_channel" text NULL,
  "reply_received_at" timestamptz NULL,
  "reply_recorded_at" timestamptz NULL,
  "reply_recorded_by_admin_id" bigint NULL,
  "replied_by_account_id" bigint NULL,
  "withdrawn_at" timestamptz NULL,
  "withdrawn_by_admin_id" bigint NULL,
  "withdraw_cause" text NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "case_inquiries_request_key" UNIQUE ("created_by_admin_id", "request_id"),
  CONSTRAINT "case_inquiries_admin_check" CHECK (created_by_admin_id > 0),
  CONSTRAINT "case_inquiries_due_check" CHECK (due_at > created_at),
  CONSTRAINT "case_inquiries_kind_check" CHECK (kind = ANY (ARRAY['RECORDS'::text, 'EXPLANATION'::text])),
  CONSTRAINT "case_inquiries_message_check" CHECK ((char_length(message) >= 1) AND (char_length(message) <= 2000)),
  CONSTRAINT "case_inquiries_reply_check" CHECK ((((reply_body IS NULL) AND (reply_channel IS NULL) AND (reply_received_at IS NULL) AND (reply_recorded_at IS NULL) AND (reply_recorded_by_admin_id IS NULL) AND (replied_by_account_id IS NULL)) OR ((char_length(reply_body) >= 1) AND (char_length(reply_body) <= 4000) AND (reply_received_at >= created_at) AND (reply_recorded_at >= reply_received_at) AND (((reply_channel = ANY (ARRAY['PHONE'::text, 'EMAIL'::text, 'MESSAGING'::text, 'OTHER'::text])) AND (reply_recorded_by_admin_id > 0) AND (replied_by_account_id IS NULL)) OR ((reply_channel = 'SELLER_CENTER'::text) AND (replied_by_account_id > 0) AND (reply_recorded_by_admin_id IS NULL))))) IS TRUE),
  CONSTRAINT "case_inquiries_request_check" CHECK ((request_id IS NULL) = (request_hash IS NULL)),
  CONSTRAINT "case_inquiries_terminal_check" CHECK ((reply_received_at IS NULL) OR (withdrawn_at IS NULL)),
  CONSTRAINT "case_inquiries_withdraw_check" CHECK ((((withdrawn_at IS NULL) AND (withdrawn_by_admin_id IS NULL) AND (withdraw_cause IS NULL)) OR ((withdrawn_at >= created_at) AND (withdrawn_by_admin_id > 0) AND (withdraw_cause = ANY (ARRAY['ADMIN'::text, 'CASE_CLOSED'::text])))) IS TRUE)
);
CREATE INDEX "case_inquiries_case" ON "moderation"."case_inquiries" ("case_id", "created_at", "id");
CREATE UNIQUE INDEX "case_inquiries_one_open" ON "moderation"."case_inquiries" ("case_id") WHERE ((reply_received_at IS NULL) AND (withdrawn_at IS NULL));
CREATE INDEX "case_inquiries_open_due" ON "moderation"."case_inquiries" ("due_at", "id") WHERE ((reply_received_at IS NULL) AND (withdrawn_at IS NULL));
CREATE TABLE "moderation"."case_inquiry_reply_evidence" (
  "inquiry_id" uuid NOT NULL,
  "position" integer NOT NULL,
  "asset_id" uuid NOT NULL,
  "object_key" text NOT NULL,
  PRIMARY KEY ("inquiry_id", "position"),
  CONSTRAINT "case_inquiry_reply_evidence_asset_check" CHECK (object_key <> ''::text),
  CONSTRAINT "case_inquiry_reply_evidence_position_check" CHECK (("position" >= 0) AND ("position" <= 4))
);
CREATE TABLE "moderation"."evidence_accesses" (
  "access_id" uuid NOT NULL,
  "report_id" uuid NULL,
  "submission_seq" smallint NULL,
  "request_id" uuid NULL,
  "inquiry_id" uuid NULL,
  "position" integer NOT NULL,
  "admin_id" bigint NOT NULL,
  "accessed_at" timestamptz NOT NULL,
  PRIMARY KEY ("access_id"),
  CONSTRAINT "evidence_accesses_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "evidence_accesses_owner_check" CHECK (num_nonnulls(report_id, request_id, inquiry_id) = 1),
  CONSTRAINT "evidence_accesses_seq_check" CHECK ((report_id IS NULL) = (submission_seq IS NULL))
);
CREATE INDEX "evidence_accesses_inquiry" ON "moderation"."evidence_accesses" ("inquiry_id", "accessed_at" DESC) WHERE (inquiry_id IS NOT NULL);
CREATE INDEX "evidence_accesses_report" ON "moderation"."evidence_accesses" ("report_id", "accessed_at" DESC) WHERE (report_id IS NOT NULL);
CREATE INDEX "evidence_accesses_request" ON "moderation"."evidence_accesses" ("request_id", "accessed_at" DESC) WHERE (request_id IS NOT NULL);
CREATE TABLE "moderation"."finding_authority_orders" (
  "violation_id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  PRIMARY KEY ("violation_id", "order_id")
);
CREATE INDEX "finding_authority_orders_order" ON "moderation"."finding_authority_orders" ("order_id");
CREATE TABLE "moderation"."finding_moderation_reports" (
  "violation_id" uuid NOT NULL,
  "report_id" uuid NOT NULL,
  PRIMARY KEY ("violation_id", "report_id")
);
CREATE INDEX "finding_moderation_reports_report" ON "moderation"."finding_moderation_reports" ("report_id");
CREATE TABLE "moderation"."finding_reports" (
  "violation_id" uuid NOT NULL,
  "report_id" uuid NOT NULL,
  PRIMARY KEY ("violation_id", "report_id")
);
CREATE INDEX "finding_reports_report" ON "moderation"."finding_reports" ("report_id");
CREATE TABLE "moderation"."governance_notes" (
  "note_id" uuid NOT NULL,
  "measure_id" uuid NULL,
  "case_id" uuid NULL,
  "admin_id" bigint NOT NULL,
  "body" text NOT NULL,
  "severity_from" text NULL,
  "severity_to" text NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("note_id"),
  CONSTRAINT "governance_notes_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "governance_notes_body_check" CHECK ((char_length(body) >= 1) AND (char_length(body) <= 2000)),
  CONSTRAINT "governance_notes_owner_check" CHECK (num_nonnulls(case_id, measure_id) = 1),
  CONSTRAINT "governance_notes_severity_check" CHECK (((severity_from IS NULL) = (severity_to IS NULL)) AND ((severity_from IS NULL) OR ((case_id IS NOT NULL) AND (severity_from <> severity_to) AND (severity_from = ANY (ARRAY['LOW'::text, 'MEDIUM'::text, 'HIGH'::text, 'CRITICAL'::text])) AND (severity_to = ANY (ARRAY['LOW'::text, 'MEDIUM'::text, 'HIGH'::text, 'CRITICAL'::text])))))
);
CREATE INDEX "governance_notes_case" ON "moderation"."governance_notes" ("case_id", "created_at", "note_id") WHERE (case_id IS NOT NULL);
CREATE INDEX "governance_notes_measure" ON "moderation"."governance_notes" ("measure_id", "created_at", "note_id");
CREATE TABLE "moderation"."match_reviews" (
  "id" uuid NOT NULL,
  "match_event_id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "account_id" bigint NOT NULL,
  "source_measure_id" uuid NOT NULL,
  "content_kind" text NOT NULL,
  "content_id" uuid NOT NULL,
  "evidence_owner_kind" text NULL,
  "evidence_snapshot_id" uuid NULL,
  "measure_id" uuid NULL,
  "status" text NOT NULL DEFAULT 'OPEN',
  "version" bigint NOT NULL DEFAULT 1,
  "opened_at" timestamptz NOT NULL,
  "due_at" timestamptz NOT NULL,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  "closed_at" timestamptz NULL,
  "closed_by_admin_id" bigint NULL,
  "closed_by_system_cause" text NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "match_reviews_match_event_id_key" UNIQUE ("match_event_id"),
  CONSTRAINT "match_reviews_actor_check" CHECK (((status = 'OPEN'::text) AND (closed_by_admin_id IS NULL) AND (closed_by_system_cause IS NULL)) OR ((status = ANY (ARRAY['RELEASED'::text, 'CONFIRMED'::text])) AND (closed_by_admin_id IS NOT NULL) AND (closed_by_system_cause IS NULL)) OR ((status = 'VOIDED'::text) AND (num_nonnulls(closed_by_admin_id, closed_by_system_cause) = 1))),
  CONSTRAINT "match_reviews_admin_check" CHECK (((closed_by_admin_id IS NULL) OR (closed_by_admin_id > 0)) AND (closed_by_system_cause = ANY (ARRAY['STORE_CLOSED'::text, 'CONTENT_MATCH'::text, 'MEASURE_ENDED'::text]))),
  CONSTRAINT "match_reviews_closed_check" CHECK (((status = 'OPEN'::text) = (closed_at IS NULL)) AND ((closed_at IS NULL) OR (closed_at >= opened_at))),
  CONSTRAINT "match_reviews_confirmed_measure_check" CHECK ((status <> 'CONFIRMED'::text) OR (measure_id IS NOT NULL)),
  CONSTRAINT "match_reviews_evidence_ref_check" CHECK (((evidence_owner_kind IS NULL) = (evidence_snapshot_id IS NULL)) AND ((evidence_owner_kind IS NULL) OR ((content_kind = 'POST'::text) AND (evidence_owner_kind = 'SOCIAL'::text)) OR ((content_kind = 'PRODUCT'::text) AND (evidence_owner_kind = 'CATALOG'::text)))),
  CONSTRAINT "match_reviews_kind_check" CHECK (content_kind = ANY (ARRAY['PRODUCT'::text, 'POST'::text])),
  CONSTRAINT "match_reviews_opened_check" CHECK ((opened_at >= created_at) AND (due_at > opened_at)),
  CONSTRAINT "match_reviews_status_check" CHECK (status = ANY (ARRAY['OPEN'::text, 'RELEASED'::text, 'CONFIRMED'::text, 'VOIDED'::text])),
  CONSTRAINT "match_reviews_version_check" CHECK (version >= 1)
);
CREATE UNIQUE INDEX "match_reviews_measure" ON "moderation"."match_reviews" ("measure_id") WHERE (measure_id IS NOT NULL);
CREATE UNIQUE INDEX "match_reviews_open_content" ON "moderation"."match_reviews" ("content_kind", "content_id") WHERE (status = 'OPEN'::text);
CREATE INDEX "match_reviews_open_due" ON "moderation"."match_reviews" ("due_at", "opened_at", "id") WHERE (status = 'OPEN'::text);
CREATE INDEX "match_reviews_source_measure" ON "moderation"."match_reviews" ("source_measure_id") WHERE (status = 'OPEN'::text);
CREATE TABLE "moderation"."measure_contents" (
  "measure_id" uuid NOT NULL,
  "content_kind" text NOT NULL,
  "content_id" uuid NOT NULL,
  "measure_status" text NOT NULL DEFAULT 'ENFORCED',
  "evidence_owner_kind" text NULL,
  "evidence_snapshot_id" uuid NULL,
  PRIMARY KEY ("measure_id", "content_kind", "content_id"),
  CONSTRAINT "measure_contents_content_kind_check" CHECK (content_kind = ANY (ARRAY['POST'::text, 'COMMENT'::text, 'FORUM_ENTRY'::text, 'CHAT_MESSAGE'::text, 'REVIEW_REPLY'::text, 'PRODUCT'::text])),
  CONSTRAINT "measure_contents_evidence_ref_check" CHECK (((evidence_owner_kind IS NULL) = (evidence_snapshot_id IS NULL)) AND ((evidence_owner_kind IS NULL) OR ((content_kind = ANY (ARRAY['POST'::text, 'COMMENT'::text, 'FORUM_ENTRY'::text])) AND (evidence_owner_kind = 'SOCIAL'::text)) OR ((content_kind = 'CHAT_MESSAGE'::text) AND (evidence_owner_kind = 'IM'::text)) OR ((content_kind = 'REVIEW_REPLY'::text) AND (evidence_owner_kind = 'REVIEW'::text)) OR ((content_kind = 'PRODUCT'::text) AND (evidence_owner_kind = 'CATALOG'::text))))
);
CREATE UNIQUE INDEX "measure_contents_one_enforced" ON "moderation"."measure_contents" ("content_kind", "content_id") WHERE (measure_status = 'ENFORCED'::text);
CREATE TABLE "moderation"."measure_findings" (
  "measure_id" uuid NOT NULL,
  "violation_id" uuid NOT NULL,
  PRIMARY KEY ("measure_id", "violation_id")
);
CREATE INDEX "measure_findings_violation" ON "moderation"."measure_findings" ("violation_id");
CREATE TABLE "moderation"."measure_linked_reviews" (
  "measure_id" uuid NOT NULL,
  "account_id" bigint NOT NULL,
  "reviewed_at" timestamptz NOT NULL,
  "reviewed_by_admin_id" bigint NOT NULL,
  PRIMARY KEY ("measure_id", "account_id"),
  CONSTRAINT "measure_linked_reviews_admin_check" CHECK (reviewed_by_admin_id > 0)
);
CREATE TABLE "moderation"."measure_request_evidence" (
  "request_id" uuid NOT NULL,
  "position" integer NOT NULL,
  "asset_id" uuid NOT NULL,
  "object_key" text NOT NULL,
  PRIMARY KEY ("request_id", "position"),
  CONSTRAINT "measure_request_evidence_asset_check" CHECK (object_key <> ''::text),
  CONSTRAINT "measure_request_evidence_position_check" CHECK (("position" >= 0) AND ("position" < 5))
);
CREATE TABLE "moderation"."measure_requests" (
  "id" uuid NOT NULL,
  "measure_id" uuid NOT NULL,
  "kind" text NOT NULL,
  "state" text NOT NULL,
  "reason" text NOT NULL,
  "revision" integer NOT NULL,
  "submitted_at" timestamptz NOT NULL,
  "decision_reason" text NULL,
  "decided_by_admin_id" bigint NULL,
  "decided_at" timestamptz NULL,
  "basis" text NOT NULL,
  "close_cause" text NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "measure_requests_close_cause_check" CHECK (close_cause = ANY (ARRAY['REVOKED'::text, 'ENDED'::text])),
  CONSTRAINT "measure_requests_decision_check" CHECK (((state = 'PENDING'::text) AND (decision_reason IS NULL) AND (decided_by_admin_id IS NULL) AND (decided_at IS NULL) AND (close_cause IS NULL)) OR ((state = ANY (ARRAY['ACCEPTED'::text, 'REJECTED'::text])) AND (decision_reason IS NOT NULL) AND ((char_length(decision_reason) >= 1) AND (char_length(decision_reason) <= 2000)) AND (decided_by_admin_id IS NOT NULL) AND (decided_by_admin_id > 0) AND (decided_at IS NOT NULL) AND (decided_at >= submitted_at) AND (close_cause IS NULL)) OR ((state = 'CLOSED'::text) AND (decision_reason IS NULL) AND (close_cause IS NOT NULL) AND ((decided_by_admin_id IS NULL) OR (decided_by_admin_id > 0)) AND (decided_at IS NOT NULL) AND (decided_at >= submitted_at))),
  CONSTRAINT "measure_requests_decision_reason_text_check" CHECK (decision_reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text),
  CONSTRAINT "measure_requests_kind_check" CHECK (kind = ANY (ARRAY['APPEAL'::text, 'REMEDIATION'::text])),
  CONSTRAINT "measure_requests_reason_check" CHECK ((char_length(reason) >= 1) AND (char_length(reason) <= 2000) AND (reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "measure_requests_remediation_basis_check" CHECK ((kind <> 'REMEDIATION'::text) OR (basis = 'RISK'::text)),
  CONSTRAINT "measure_requests_state_check" CHECK (state = ANY (ARRAY['PENDING'::text, 'ACCEPTED'::text, 'REJECTED'::text, 'CLOSED'::text]))
);
CREATE UNIQUE INDEX "measure_requests_one_appeal" ON "moderation"."measure_requests" ("measure_id") WHERE (kind = 'APPEAL'::text);
CREATE UNIQUE INDEX "measure_requests_one_pending" ON "moderation"."measure_requests" ("measure_id") WHERE (state = 'PENDING'::text);
CREATE INDEX "measure_requests_pending" ON "moderation"."measure_requests" ("submitted_at", "id") WHERE (state = 'PENDING'::text);
CREATE TABLE "moderation"."measure_revisions" (
  "measure_id" uuid NOT NULL,
  "revision" integer NOT NULL,
  "statement_to_seller" text NOT NULL,
  "ends_at" timestamptz NULL,
  "admin_id" bigint NULL,
  "system_cause" text NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("measure_id", "revision"),
  CONSTRAINT "measure_revisions_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "measure_revisions_author_check" CHECK ((system_cause IS NULL) = (admin_id IS NOT NULL)),
  CONSTRAINT "measure_revisions_revision_check" CHECK (revision >= 1),
  CONSTRAINT "measure_revisions_statement_check" CHECK ((char_length(statement_to_seller) >= 1) AND (char_length(statement_to_seller) <= 2000) AND (statement_to_seller !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "measure_revisions_system_cause_check" CHECK (system_cause = ANY (ARRAY['STORE_CLOSED'::text, 'CONTENT_MATCH'::text]))
);
CREATE TABLE "moderation"."measures" (
  "id" uuid NOT NULL,
  "account_id" bigint NOT NULL,
  "store_id" bigint NOT NULL,
  "kind" text NOT NULL,
  "basis" text NOT NULL,
  "risk_ground" text NULL,
  "lead_finding_id" uuid NULL,
  "review_by" timestamptz NULL,
  "statement_to_seller" text NOT NULL,
  "starts_at" timestamptz NOT NULL,
  "ends_at" timestamptz NULL,
  "termination_ground" text NULL,
  "derived_from_measure_id" uuid NULL,
  "derivation" text NULL,
  "source_case_id" uuid NULL,
  "status" text NOT NULL DEFAULT 'ENFORCED',
  "version" bigint NOT NULL DEFAULT 1,
  "current_revision" integer NOT NULL,
  "request_id" uuid NULL,
  "request_hash" bytea NULL,
  "created_by_admin_id" bigint NULL,
  "system_cause" text NULL,
  "automated_detection" boolean NOT NULL DEFAULT false,
  "automated_decision" text NOT NULL DEFAULT 'NOT',
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  "revoked_reason" text NULL,
  "revoked_by_admin_id" bigint NULL,
  "revoked_by_system_cause" text NULL,
  "revoked_at" timestamptz NULL,
  "revoked_cascade_from_measure_id" uuid NULL,
  "source_authority_order_id" uuid NULL,
  "cancel_unshipped_orders" boolean NOT NULL DEFAULT false,
  PRIMARY KEY ("id"),
  CONSTRAINT "measures_id_basis_key" UNIQUE ("id", "basis"),
  CONSTRAINT "measures_derived_from_measure_id_fkey" FOREIGN KEY ("derived_from_measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "measures_revoked_cascade_from_measure_id_fkey" FOREIGN KEY ("revoked_cascade_from_measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "measures_admin_check" CHECK ((num_nonnulls(created_by_admin_id, system_cause) = 1) AND ((created_by_admin_id IS NULL) OR (created_by_admin_id > 0)) AND ((revoked_by_admin_id IS NULL) OR (revoked_by_admin_id > 0)) AND (revoked_by_system_cause = ANY (ARRAY['STORE_CLOSED'::text, 'CONTENT_MATCH'::text, 'MEASURE_ENDED'::text]))),
  CONSTRAINT "measures_automated_check" CHECK (((system_cause IS NOT NULL) AND automated_detection AND (automated_decision = ANY (ARRAY['FULLY'::text, 'PARTIALLY'::text]))) OR ((system_cause IS NULL) AND (automated_decision = 'NOT'::text))),
  CONSTRAINT "measures_basis_check" CHECK (((basis = 'RISK'::text) = (risk_ground IS NOT NULL)) AND ((basis = 'VIOLATION'::text) = (lead_finding_id IS NOT NULL)) AND ((basis = 'RISK'::text) = (review_by IS NOT NULL)) AND ((basis <> 'RISK'::text) OR (kind = 'SUSPENSION'::text))),
  CONSTRAINT "measures_basis_value_check" CHECK (basis = ANY (ARRAY['VIOLATION'::text, 'RISK'::text, 'CONTRACT'::text])),
  CONSTRAINT "measures_breach_check" CHECK ((termination_ground <> 'MATERIAL_BREACH'::text) OR (basis = 'VIOLATION'::text)),
  CONSTRAINT "measures_cancel_unshipped_check" CHECK ((kind = 'TERMINATION'::text) OR (NOT cancel_unshipped_orders)),
  CONSTRAINT "measures_contract_check" CHECK ((basis <> 'CONTRACT'::text) OR (kind = 'TERMINATION'::text) OR ((kind = 'CONTENT_TAKEDOWN'::text) AND (NOT (derivation IS DISTINCT FROM 'CONTENT_MATCH'::text)))),
  CONSTRAINT "measures_derivation_check" CHECK (((derived_from_measure_id IS NULL) = (derivation IS NULL)) AND (derivation = ANY (ARRAY['LINKED_ACCOUNT'::text, 'CONTENT_MATCH'::text])) AND ((NOT (derivation IS DISTINCT FROM 'LINKED_ACCOUNT'::text)) = (NOT (termination_ground IS DISTINCT FROM 'LINKED_ACCOUNT'::text))) AND ((derivation IS DISTINCT FROM 'CONTENT_MATCH'::text) OR (kind = 'CONTENT_TAKEDOWN'::text))),
  CONSTRAINT "measures_ends_check" CHECK ((ends_at IS NULL) OR (ends_at > created_at)),
  CONSTRAINT "measures_ground_basis_check" CHECK ((termination_ground <> ALL (ARRAY['NOTICE'::text, 'LINKED_ACCOUNT'::text])) OR (basis = 'CONTRACT'::text)),
  CONSTRAINT "measures_kind_check" CHECK (kind = ANY (ARRAY['WARNING'::text, 'SUSPENSION'::text, 'TERMINATION'::text, 'CONTENT_TAKEDOWN'::text])),
  CONSTRAINT "measures_period_check" CHECK (((kind <> 'WARNING'::text) OR (ends_at IS NULL)) AND ((basis <> 'VIOLATION'::text) OR (kind <> 'SUSPENSION'::text) OR (ends_at IS NOT NULL))),
  CONSTRAINT "measures_request_check" CHECK (((request_id IS NULL) = (request_hash IS NULL)) AND ((request_hash IS NULL) OR (octet_length(request_hash) = 32))),
  CONSTRAINT "measures_review_check" CHECK ((review_by IS NULL) OR (review_by > created_at)),
  CONSTRAINT "measures_revision_check" CHECK (current_revision >= 1),
  CONSTRAINT "measures_revoked_check" CHECK (((status = 'REVOKED'::text) = (revoked_at IS NOT NULL)) AND ((revoked_at IS NULL) = (revoked_reason IS NULL)) AND (((revoked_at IS NULL) AND (num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 0)) OR ((revoked_at IS NOT NULL) AND (num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 1))) AND (NOT (((revoked_reason IS NOT NULL) AND (revoked_reason = 'CASCADED'::text)) IS DISTINCT FROM (revoked_cascade_from_measure_id IS NOT NULL))) AND ((revoked_at IS NULL) OR (revoked_at >= created_at))),
  CONSTRAINT "measures_revoked_reason_check" CHECK (revoked_reason = ANY (ARRAY['APPEAL_ACCEPTED'::text, 'ADMIN_CORRECTION'::text, 'EXTERNAL_DECISION'::text, 'OTHER'::text, 'CASCADED'::text])),
  CONSTRAINT "measures_risk_ground_check" CHECK (risk_ground = ANY (ARRAY['TRANSACTION'::text, 'FOOD_SAFETY'::text, 'FRAUD'::text, 'PERSONAL_DATA'::text, 'INFRINGEMENT'::text, 'SECURITY'::text, 'FULFILLMENT'::text, 'EXTERNAL_ORDER'::text])),
  CONSTRAINT "measures_starts_check" CHECK ((starts_at >= created_at) AND ((kind = 'TERMINATION'::text) OR (starts_at = created_at)) AND ((termination_ground IS DISTINCT FROM 'NOTICE'::text) OR (starts_at = (created_at + '720:00:00'::interval))) AND ((termination_ground IS NULL) OR (termination_ground = 'NOTICE'::text) OR (starts_at = created_at))),
  CONSTRAINT "measures_statement_check" CHECK ((char_length(statement_to_seller) >= 1) AND (char_length(statement_to_seller) <= 2000) AND (statement_to_seller !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "measures_status_check" CHECK (status = ANY (ARRAY['ENFORCED'::text, 'REVOKED'::text])),
  CONSTRAINT "measures_system_cause_check" CHECK (system_cause = 'CONTENT_MATCH'::text),
  CONSTRAINT "measures_system_request_check" CHECK ((system_cause IS NULL) OR (request_id IS NOT NULL)),
  CONSTRAINT "measures_takedown_check" CHECK ((kind <> 'CONTENT_TAKEDOWN'::text) OR (((basis = 'VIOLATION'::text) OR ((basis = 'CONTRACT'::text) AND (NOT (derivation IS DISTINCT FROM 'CONTENT_MATCH'::text)))) AND (starts_at = created_at) AND (ends_at IS NULL))),
  CONSTRAINT "measures_termination_check" CHECK ((kind = 'TERMINATION'::text) = (termination_ground IS NOT NULL)),
  CONSTRAINT "measures_termination_ground_check" CHECK (termination_ground = ANY (ARRAY['NOTICE'::text, 'MATERIAL_BREACH'::text, 'CEASED_BUSINESS'::text, 'DISSOLUTION'::text, 'BANKRUPTCY'::text, 'LICENSE_REVOKED'::text, 'FOOD_SAFETY_INCIDENT'::text, 'FRAUD'::text, 'PLATFORM_SECURITY'::text, 'OTHER_SERIOUS'::text, 'LINKED_ACCOUNT'::text])),
  CONSTRAINT "measures_version_check" CHECK (version >= 1)
);
CREATE INDEX "measures_account" ON "moderation"."measures" ("account_id", "created_at" DESC, "id" DESC);
CREATE INDEX "measures_active_open" ON "moderation"."measures" ("starts_at") WHERE ((status = 'ENFORCED'::text) AND (kind = ANY (ARRAY['SUSPENSION'::text, 'TERMINATION'::text])) AND (ends_at IS NULL));
CREATE INDEX "measures_active_timed" ON "moderation"."measures" ("ends_at", "starts_at") WHERE ((status = 'ENFORCED'::text) AND (kind = ANY (ARRAY['SUSPENSION'::text, 'TERMINATION'::text])) AND (ends_at IS NOT NULL));
CREATE INDEX "measures_created" ON "moderation"."measures" ("created_at" DESC, "id" DESC);
CREATE INDEX "measures_enforced_suspension" ON "moderation"."measures" ("account_id", "starts_at", "ends_at") WHERE ((status = 'ENFORCED'::text) AND (kind = ANY (ARRAY['SUSPENSION'::text, 'TERMINATION'::text])));
CREATE UNIQUE INDEX "measures_id_status" ON "moderation"."measures" ("id", "status");
CREATE UNIQUE INDEX "measures_linked_source" ON "moderation"."measures" ("derived_from_measure_id", "account_id") WHERE ((derivation = 'LINKED_ACCOUNT'::text) AND (status = 'ENFORCED'::text));
CREATE UNIQUE INDEX "measures_request_admin" ON "moderation"."measures" ("created_by_admin_id", "request_id") WHERE (system_cause IS NULL);
CREATE UNIQUE INDEX "measures_request_system" ON "moderation"."measures" ("system_cause", "request_id") WHERE (system_cause IS NOT NULL);
CREATE INDEX "measures_review" ON "moderation"."measures" ("review_by") WHERE ((status = 'ENFORCED'::text) AND (basis = 'RISK'::text));
CREATE INDEX "measures_source" ON "moderation"."measures" ("derived_from_measure_id") WHERE (derived_from_measure_id IS NOT NULL);
CREATE INDEX "measures_source_authority_order" ON "moderation"."measures" ("source_authority_order_id") WHERE (source_authority_order_id IS NOT NULL);
CREATE INDEX "measures_source_case" ON "moderation"."measures" ("source_case_id") WHERE (source_case_id IS NOT NULL);
CREATE TABLE "moderation"."report_case_moves" (
  "id" uuid NOT NULL,
  "report_id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "from_case_id" uuid NOT NULL,
  "to_case_id" uuid NOT NULL,
  "admin_id" bigint NOT NULL,
  "moved_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "report_case_moves_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "report_case_moves_distinct_check" CHECK (from_case_id <> to_case_id)
);
CREATE INDEX "report_case_moves_from" ON "moderation"."report_case_moves" ("from_case_id", "moved_at", "id");
CREATE INDEX "report_case_moves_to" ON "moderation"."report_case_moves" ("to_case_id", "moved_at", "id");
CREATE TABLE "moderation"."report_evidence" (
  "report_id" uuid NOT NULL,
  "submission_seq" smallint NOT NULL,
  "position" integer NOT NULL,
  "supplement_id" uuid NULL,
  "asset_id" uuid NOT NULL,
  "object_key" text NOT NULL,
  PRIMARY KEY ("report_id", "submission_seq", "position"),
  CONSTRAINT "report_evidence_asset_check" CHECK (object_key <> ''::text),
  CONSTRAINT "report_evidence_position_check" CHECK (("position" >= 0) AND ("position" <= 4)),
  CONSTRAINT "report_evidence_submission_check" CHECK ((submission_seq >= 0) AND (submission_seq <= 10)),
  CONSTRAINT "report_evidence_supplement_check" CHECK ((submission_seq = 0) = (supplement_id IS NULL))
);
CREATE TABLE "moderation"."report_supplements" (
  "id" uuid NOT NULL,
  "report_id" uuid NOT NULL,
  "description" text NOT NULL,
  "seq" smallint NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "report_supplements_report_key" UNIQUE ("id", "report_id"),
  CONSTRAINT "report_supplements_report_seq_key" UNIQUE ("report_id", "seq"),
  CONSTRAINT "report_supplements_seq_key" UNIQUE ("id", "report_id", "seq"),
  CONSTRAINT "report_supplements_description_check" CHECK ((char_length(description) >= 1) AND (char_length(description) <= 2000)),
  CONSTRAINT "report_supplements_seq_check" CHECK ((seq >= 1) AND (seq <= 10))
);
CREATE INDEX "report_supplements_report" ON "moderation"."report_supplements" ("report_id", "created_at", "id");
CREATE TABLE "moderation"."store_cases" (
  "id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "category" text NOT NULL,
  "severity" text NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "opened_at" timestamptz NOT NULL,
  "opened_by_admin_id" bigint NOT NULL,
  "closed_at" timestamptz NULL,
  "closed_by_admin_id" bigint NULL,
  "close_reason" text NULL,
  "decision" text NULL,
  "decision_note" text NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "cases_report_key" UNIQUE ("id", "store_id", "category"),
  CONSTRAINT "cases_store_key" UNIQUE ("id", "store_id"),
  CONSTRAINT "cases_admin_check" CHECK (opened_by_admin_id > 0),
  CONSTRAINT "cases_decision_note_text_check" CHECK (decision_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text),
  CONSTRAINT "cases_updated_check" CHECK (updated_at >= opened_at),
  CONSTRAINT "store_cases_category_check" CHECK (category = ANY (ARRAY['FOOD_SAFETY'::text, 'PROHIBITED_GOODS'::text, 'UNLICENSED_SALE'::text, 'MISLEADING_INFO'::text, 'FAKE_CERTIFICATION'::text, 'COUNTERFEIT'::text, 'IP_INFRINGEMENT'::text, 'FRAUD'::text, 'OFF_PLATFORM_TRADE'::text, 'PRIVACY'::text, 'IMPERSONATION'::text, 'PLATFORM_ABUSE'::text, 'SPAM'::text, 'HARASSMENT'::text, 'HATE'::text, 'SEXUAL_CONTENT'::text])),
  CONSTRAINT "store_cases_close_check" CHECK ((((closed_at IS NULL) AND (closed_by_admin_id IS NULL) AND (close_reason IS NULL) AND (decision IS NULL) AND (decision_note IS NULL)) OR ((closed_at >= opened_at) AND (closed_by_admin_id > 0) AND (close_reason = 'DECIDED'::text) AND (decision = ANY (ARRAY['ACTION_TAKEN'::text, 'NO_ACTION'::text])) AND ((decision_note IS NULL) OR ((char_length(decision_note) >= 1) AND (char_length(decision_note) <= 2000)))) OR ((closed_at >= opened_at) AND (closed_by_admin_id > 0) AND (close_reason = 'NO_REPORTS'::text) AND (decision IS NULL) AND (decision_note IS NULL))) IS TRUE),
  CONSTRAINT "store_cases_severity_check" CHECK (severity = ANY (ARRAY['LOW'::text, 'MEDIUM'::text, 'HIGH'::text, 'CRITICAL'::text])),
  CONSTRAINT "store_cases_version_check" CHECK (version >= 1)
);
CREATE INDEX "store_cases_closed" ON "moderation"."store_cases" ("opened_at" DESC, "id" DESC) WHERE (closed_at IS NOT NULL);
CREATE UNIQUE INDEX "store_cases_one_open" ON "moderation"."store_cases" ("store_id", "category") WHERE (closed_at IS NULL);
CREATE INDEX "store_cases_open" ON "moderation"."store_cases" ("opened_at" DESC, "id" DESC) WHERE (closed_at IS NULL);
CREATE INDEX "store_cases_opened" ON "moderation"."store_cases" ("opened_at" DESC, "id" DESC);
CREATE INDEX "store_cases_store" ON "moderation"."store_cases" ("store_id", "opened_at" DESC, "id" DESC);
CREATE TABLE "moderation"."store_reports" (
  "id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "product_id" text NULL,
  "order_no" text NULL,
  "category" text NOT NULL,
  "description" text NOT NULL,
  "reporter_buyer_id" bigint NOT NULL,
  "case_id" uuid NULL,
  "assessed_category" text NULL,
  "triaged_at" timestamptz NULL,
  "triaged_by_admin_id" bigint NULL,
  "outcome" text NULL,
  "resolved_at" timestamptz NULL,
  "resolved_by_admin_id" bigint NULL,
  "resolution_note" text NULL,
  "supplements_seen_seq" smallint NOT NULL DEFAULT 0,
  "version" bigint NOT NULL DEFAULT 1,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "reports_store_key" UNIQUE ("id", "store_id"),
  CONSTRAINT "reports_admin_check" CHECK ((triaged_by_admin_id > 0) AND (resolved_by_admin_id > 0)),
  CONSTRAINT "reports_description_check" CHECK ((char_length(description) >= 1) AND (char_length(description) <= 2000)),
  CONSTRAINT "reports_order_no_check" CHECK ((char_length(order_no) >= 1) AND (char_length(order_no) <= 64)),
  CONSTRAINT "reports_product_id_check" CHECK ((char_length(product_id) >= 1) AND (char_length(product_id) <= 64)),
  CONSTRAINT "reports_supplements_seen_check" CHECK ((supplements_seen_seq >= 0) AND (supplements_seen_seq <= 10)),
  CONSTRAINT "store_reports_action_taken_check" CHECK ((outcome IS DISTINCT FROM 'ACTION_TAKEN'::text) OR (case_id IS NOT NULL)),
  CONSTRAINT "store_reports_category_check" CHECK (category = ANY (ARRAY['FOOD_SAFETY'::text, 'PROHIBITED_GOODS'::text, 'UNLICENSED_SALE'::text, 'MISLEADING_INFO'::text, 'FAKE_CERTIFICATION'::text, 'COUNTERFEIT'::text, 'IP_INFRINGEMENT'::text, 'FRAUD'::text, 'OFF_PLATFORM_TRADE'::text, 'PRIVACY'::text, 'IMPERSONATION'::text, 'OTHER'::text])),
  CONSTRAINT "store_reports_counts_check" CHECK (version >= 1),
  CONSTRAINT "store_reports_outcome_check" CHECK (outcome = ANY (ARRAY['ACTION_TAKEN'::text, 'NO_VIOLATION'::text, 'INSUFFICIENT'::text, 'DUPLICATE'::text, 'ABUSIVE'::text])),
  CONSTRAINT "store_reports_reporter_check" CHECK (reporter_buyer_id > 0),
  CONSTRAINT "store_reports_resolved_check" CHECK (((outcome IS NULL) = (resolved_at IS NULL)) AND ((resolved_at IS NULL) = (resolved_by_admin_id IS NULL)) AND ((resolution_note IS NULL) OR ((resolved_at IS NOT NULL) AND ((char_length(resolution_note) >= 1) AND (char_length(resolution_note) <= 2000)))) AND ((resolved_at IS NULL) OR (resolved_at >= created_at))),
  CONSTRAINT "store_reports_triage_check" CHECK (((case_id IS NULL) = (assessed_category IS NULL)) AND ((case_id IS NULL) = (triaged_at IS NULL)) AND ((triaged_at IS NULL) = (triaged_by_admin_id IS NULL)) AND ((triaged_at IS NULL) OR (triaged_at >= created_at)))
);
CREATE INDEX "store_reports_awaiting_triage" ON "moderation"."store_reports" ("created_at", "id") WHERE ((case_id IS NULL) AND (outcome IS NULL));
CREATE UNIQUE INDEX "store_reports_buyer_daily" ON "moderation"."store_reports" ("reporter_buyer_id", "store_id", "category", (((created_at AT TIME ZONE 'Asia/Taipei'::text))::date)) WHERE (outcome IS NULL);
CREATE INDEX "store_reports_case" ON "moderation"."store_reports" ("case_id", "created_at", "id") WHERE (case_id IS NOT NULL);
CREATE INDEX "store_reports_created" ON "moderation"."store_reports" ("created_at" DESC, "id" DESC);
CREATE INDEX "store_reports_reporter" ON "moderation"."store_reports" ("reporter_buyer_id", "created_at" DESC, "id" DESC);
CREATE INDEX "store_reports_store" ON "moderation"."store_reports" ("store_id", "created_at" DESC, "id" DESC);
CREATE TABLE "moderation"."violations" (
  "id" uuid NOT NULL,
  "store_id" bigint NOT NULL,
  "account_id" bigint NOT NULL,
  "category" text NOT NULL,
  "severity" text NOT NULL,
  "escalated_from" text NULL,
  "status" text NOT NULL DEFAULT 'ENFORCED',
  "origin_measure_id" uuid NOT NULL,
  "created_by_admin_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  "revoked_reason" text NULL,
  "revoked_by_admin_id" bigint NULL,
  "revoked_by_system_cause" text NULL,
  "revoked_at" timestamptz NULL,
  "revoked_cascade_from_measure_id" uuid NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "violations_admin_check" CHECK ((created_by_admin_id > 0) AND ((revoked_by_admin_id IS NULL) OR (revoked_by_admin_id > 0)) AND (revoked_by_system_cause = ANY (ARRAY['STORE_CLOSED'::text, 'CONTENT_MATCH'::text, 'MEASURE_ENDED'::text]))),
  CONSTRAINT "violations_category_check" CHECK (category = ANY (ARRAY['FOOD_SAFETY'::text, 'PROHIBITED_GOODS'::text, 'UNLICENSED_SALE'::text, 'MISLEADING_INFO'::text, 'FAKE_CERTIFICATION'::text, 'COUNTERFEIT'::text, 'IP_INFRINGEMENT'::text, 'FRAUD'::text, 'OFF_PLATFORM_TRADE'::text, 'PRIVACY'::text, 'IMPERSONATION'::text, 'PLATFORM_ABUSE'::text, 'SPAM'::text, 'HARASSMENT'::text, 'HATE'::text, 'SEXUAL_CONTENT'::text])),
  CONSTRAINT "violations_escalation_check" CHECK ((escalated_from IS NULL) OR ((escalated_from = 'MEDIUM'::text) AND (severity = 'HIGH'::text))),
  CONSTRAINT "violations_revoked_check" CHECK (((status = 'REVOKED'::text) = (revoked_at IS NOT NULL)) AND ((revoked_at IS NULL) = (revoked_reason IS NULL)) AND (((revoked_at IS NULL) AND (num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 0)) OR ((revoked_at IS NOT NULL) AND (num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 1))) AND (NOT (((revoked_reason IS NOT NULL) AND (revoked_reason = 'CASCADED'::text)) IS DISTINCT FROM (revoked_cascade_from_measure_id IS NOT NULL))) AND ((revoked_at IS NULL) OR (revoked_at >= created_at))),
  CONSTRAINT "violations_revoked_reason_check" CHECK (revoked_reason = ANY (ARRAY['APPEAL_ACCEPTED'::text, 'ADMIN_CORRECTION'::text, 'EXTERNAL_DECISION'::text, 'OTHER'::text, 'CASCADED'::text])),
  CONSTRAINT "violations_severity_check" CHECK (severity = ANY (ARRAY['LOW'::text, 'MEDIUM'::text, 'HIGH'::text, 'CRITICAL'::text])),
  CONSTRAINT "violations_status_check" CHECK (status = ANY (ARRAY['ENFORCED'::text, 'REVOKED'::text]))
);
CREATE INDEX "violations_account" ON "moderation"."violations" ("account_id", "created_at" DESC, "id" DESC);
CREATE INDEX "violations_created" ON "moderation"."violations" ("created_at" DESC, "id" DESC);
CREATE INDEX "violations_escalation" ON "moderation"."violations" ("account_id", "created_at") WHERE ((status = 'ENFORCED'::text) AND (COALESCE(escalated_from, severity) = 'MEDIUM'::text));
CREATE INDEX "violations_store" ON "moderation"."violations" ("store_id", "created_at" DESC, "id" DESC);
ALTER TABLE "moderation"."authority_order_hold_extensions" ADD CONSTRAINT "authority_order_hold_extensions_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "moderation"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."authority_order_missing_evidence" ADD CONSTRAINT "authority_order_missing_evidence_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "moderation"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."authority_order_prepurged_accounts" ADD CONSTRAINT "authority_order_prepurged_accounts_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "moderation"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."authority_order_prepurged_stores" ADD CONSTRAINT "authority_order_prepurged_stores_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "moderation"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."authority_order_targets" ADD CONSTRAINT "authority_order_targets_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "moderation"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."authority_target_notice_history" ADD CONSTRAINT "authority_target_notice_history_target_fkey" FOREIGN KEY ("order_id", "position") REFERENCES "moderation"."authority_order_targets" ("order_id", "position") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."case_inquiries" ADD CONSTRAINT "case_inquiries_case_fkey" FOREIGN KEY ("case_id", "store_id") REFERENCES "moderation"."store_cases" ("id", "store_id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."case_inquiry_reply_evidence" ADD CONSTRAINT "case_inquiry_reply_evidence_inquiry_id_fkey" FOREIGN KEY ("inquiry_id") REFERENCES "moderation"."case_inquiries" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."evidence_accesses" ADD CONSTRAINT "evidence_accesses_inquiry_fkey" FOREIGN KEY ("inquiry_id", "position") REFERENCES "moderation"."case_inquiry_reply_evidence" ("inquiry_id", "position") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "evidence_accesses_report_fkey" FOREIGN KEY ("report_id", "submission_seq", "position") REFERENCES "moderation"."report_evidence" ("report_id", "submission_seq", "position") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "evidence_accesses_request_fkey" FOREIGN KEY ("request_id", "position") REFERENCES "moderation"."measure_request_evidence" ("request_id", "position") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."finding_authority_orders" ADD CONSTRAINT "finding_authority_orders_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "moderation"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "finding_authority_orders_violation_id_fkey" FOREIGN KEY ("violation_id") REFERENCES "moderation"."violations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."finding_moderation_reports" ADD CONSTRAINT "finding_moderation_reports_report_id_fkey" FOREIGN KEY ("report_id") REFERENCES "moderation"."reports" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "finding_moderation_reports_violation_id_fkey" FOREIGN KEY ("violation_id") REFERENCES "moderation"."violations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."finding_reports" ADD CONSTRAINT "finding_reports_report_id_fkey" FOREIGN KEY ("report_id") REFERENCES "moderation"."store_reports" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "finding_reports_violation_id_fkey" FOREIGN KEY ("violation_id") REFERENCES "moderation"."violations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."governance_notes" ADD CONSTRAINT "governance_notes_case_id_fkey" FOREIGN KEY ("case_id") REFERENCES "moderation"."store_cases" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "governance_notes_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."match_reviews" ADD CONSTRAINT "match_reviews_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "match_reviews_source_measure_id_fkey" FOREIGN KEY ("source_measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."measure_contents" ADD CONSTRAINT "measure_contents_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "measure_contents_measure_status_fkey" FOREIGN KEY ("measure_id", "measure_status") REFERENCES "moderation"."measures" ("id", "status") ON UPDATE CASCADE ON DELETE NO ACTION;
ALTER TABLE "moderation"."measure_findings" ADD CONSTRAINT "measure_findings_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "measure_findings_violation_id_fkey" FOREIGN KEY ("violation_id") REFERENCES "moderation"."violations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."measure_linked_reviews" ADD CONSTRAINT "measure_linked_reviews_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."measure_request_evidence" ADD CONSTRAINT "measure_request_evidence_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "moderation"."measure_requests" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."measure_requests" ADD CONSTRAINT "measure_requests_measure_basis_fkey" FOREIGN KEY ("measure_id", "basis") REFERENCES "moderation"."measures" ("id", "basis") ON UPDATE CASCADE ON DELETE NO ACTION, ADD CONSTRAINT "measure_requests_revision_fkey" FOREIGN KEY ("measure_id", "revision") REFERENCES "moderation"."measure_revisions" ("measure_id", "revision") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."measure_revisions" ADD CONSTRAINT "measure_revisions_measure_id_fkey" FOREIGN KEY ("measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."measures" ADD CONSTRAINT "measures_current_revision_fkey" FOREIGN KEY ("id", "current_revision") REFERENCES "moderation"."measure_revisions" ("measure_id", "revision") ON UPDATE NO ACTION ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED, ADD CONSTRAINT "measures_lead_finding_fkey" FOREIGN KEY ("id", "lead_finding_id") REFERENCES "moderation"."measure_findings" ("measure_id", "violation_id") ON UPDATE NO ACTION ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED, ADD CONSTRAINT "measures_source_authority_order_id_fkey" FOREIGN KEY ("source_authority_order_id") REFERENCES "moderation"."authority_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "measures_source_case_fkey" FOREIGN KEY ("source_case_id", "store_id") REFERENCES "moderation"."store_cases" ("id", "store_id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."report_case_moves" ADD CONSTRAINT "report_case_moves_from_fkey" FOREIGN KEY ("from_case_id", "store_id") REFERENCES "moderation"."store_cases" ("id", "store_id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "report_case_moves_report_fkey" FOREIGN KEY ("report_id", "store_id") REFERENCES "moderation"."store_reports" ("id", "store_id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "report_case_moves_to_fkey" FOREIGN KEY ("to_case_id", "store_id") REFERENCES "moderation"."store_cases" ("id", "store_id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."report_evidence" ADD CONSTRAINT "report_evidence_report_id_fkey" FOREIGN KEY ("report_id") REFERENCES "moderation"."store_reports" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION, ADD CONSTRAINT "report_evidence_supplement_fkey" FOREIGN KEY ("supplement_id", "report_id", "submission_seq") REFERENCES "moderation"."report_supplements" ("id", "report_id", "seq") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."report_supplements" ADD CONSTRAINT "report_supplements_report_id_fkey" FOREIGN KEY ("report_id") REFERENCES "moderation"."store_reports" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."store_reports" ADD CONSTRAINT "store_reports_case_fkey" FOREIGN KEY ("case_id", "store_id", "assessed_category") REFERENCES "moderation"."store_cases" ("id", "store_id", "category") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "moderation"."violations" ADD CONSTRAINT "violations_origin_measure_fkey" FOREIGN KEY ("origin_measure_id", "id") REFERENCES "moderation"."measure_findings" ("measure_id", "violation_id") ON UPDATE NO ACTION ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED, ADD CONSTRAINT "violations_revoked_cascade_from_measure_fkey" FOREIGN KEY ("revoked_cascade_from_measure_id") REFERENCES "moderation"."measures" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
