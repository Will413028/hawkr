
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA offboarding;

CREATE TABLE offboarding.deletion_requests (
    id UUID PRIMARY KEY,
    account_id UUID NOT NULL,
    status TEXT NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    CONSTRAINT deletion_requests_status_check CHECK (status IN ('PENDING_ORDERS', 'COMPLETED')),
    CONSTRAINT deletion_requests_completed_check CHECK ((status = 'COMPLETED') = (completed_at IS NOT NULL)),
    CONSTRAINT deletion_requests_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, account_id]))
);
CREATE UNIQUE INDEX deletion_requests_one_pending ON offboarding.deletion_requests (account_id) WHERE status = 'PENDING_ORDERS';

CREATE TABLE offboarding.request_attempts (
    id UUID PRIMARY KEY,
    request_id UUID NOT NULL REFERENCES offboarding.deletion_requests (id),
    requester TEXT NOT NULL,
    operator_admin_id UUID,
    reason TEXT NOT NULL,
    attempted_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT request_attempts_requester_check CHECK (requester IN ('ACCOUNT_OWNER', 'ADMIN')),
    CONSTRAINT request_attempts_operator_check CHECK ((requester = 'ADMIN') = (operator_admin_id IS NOT NULL)),
    CONSTRAINT request_attempts_reason_check CHECK (char_length(reason) <= 1000 AND (requester <> 'ADMIN' OR (char_length(reason) >= 1 AND reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'))),
    CONSTRAINT request_attempts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, request_id]))
);
CREATE INDEX request_attempts_request_time ON offboarding.request_attempts (request_id, attempted_at, id);
