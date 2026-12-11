CREATE SCHEMA "idempotency";
CREATE TABLE "idempotency"."store_requests" (
  "store_id" bigint NOT NULL,
  "method" text NOT NULL,
  "request_id" uuid NOT NULL,
  "request_hash" bytea NOT NULL,
  "outcome" text NOT NULL,
  "response" bytea NULL,
  "error" bytea NULL,
  "created_at" timestamptz NOT NULL,
  "expires_at" timestamptz NOT NULL,
  PRIMARY KEY ("store_id", "method", "request_id"),
  CONSTRAINT "store_requests_expires_at_check" CHECK (expires_at > created_at),
  CONSTRAINT "store_requests_method_check" CHECK ((char_length(method) >= 1) AND (char_length(method) <= 255)),
  CONSTRAINT "store_requests_outcome_check" CHECK (outcome = ANY (ARRAY['OK'::text, 'ERROR'::text])),
  CONSTRAINT "store_requests_payload_check" CHECK (((outcome = 'OK'::text) AND (response IS NOT NULL) AND (error IS NULL)) OR ((outcome = 'ERROR'::text) AND (response IS NULL) AND (error IS NOT NULL))),
  CONSTRAINT "store_requests_request_hash_check" CHECK (octet_length(request_hash) = 32)
);
CREATE INDEX "store_requests_expires_at" ON "idempotency"."store_requests" ("expires_at");
