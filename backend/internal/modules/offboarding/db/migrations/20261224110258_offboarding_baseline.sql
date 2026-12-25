CREATE SCHEMA "offboarding";
CREATE TABLE "offboarding"."deletion_requests" (
  "id" uuid NOT NULL,
  "account_id" bigint NOT NULL,
  "status" text NOT NULL,
  "requested_at" timestamptz NOT NULL,
  "completed_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "deletion_requests_account_check" CHECK (account_id > 0),
  CONSTRAINT "deletion_requests_completed_check" CHECK ((status = 'COMPLETED'::text) = (completed_at IS NOT NULL)),
  CONSTRAINT "deletion_requests_status_check" CHECK (status = ANY (ARRAY['PENDING_ORDERS'::text, 'COMPLETED'::text]))
);
CREATE UNIQUE INDEX "deletion_requests_one_pending" ON "offboarding"."deletion_requests" ("account_id") WHERE (status = 'PENDING_ORDERS'::text);
CREATE TABLE "offboarding"."request_attempts" (
  "id" uuid NOT NULL,
  "request_id" uuid NOT NULL,
  "requester" text NOT NULL,
  "operator_admin_id" bigint NULL,
  "reason" text NOT NULL,
  "attempted_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "request_attempts_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "offboarding"."deletion_requests" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "request_attempts_operator_check" CHECK (((requester = 'ADMIN'::text) = (operator_admin_id IS NOT NULL)) AND ((operator_admin_id IS NULL) OR (operator_admin_id > 0))),
  CONSTRAINT "request_attempts_reason_check" CHECK ((char_length(reason) <= 1000) AND ((requester <> 'ADMIN'::text) OR ((char_length(reason) >= 1) AND (reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)))),
  CONSTRAINT "request_attempts_requester_check" CHECK (requester = ANY (ARRAY['ACCOUNT_OWNER'::text, 'ADMIN'::text]))
);
CREATE INDEX "request_attempts_request_time" ON "offboarding"."request_attempts" ("request_id", "attempted_at", "id");
