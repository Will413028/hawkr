
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA moderation;

CREATE TABLE moderation.cases (
    id                  UUID        PRIMARY KEY,
    target_kind         TEXT        NOT NULL,
    content_id          UUID,
    subject_buyer_id    BIGINT,
    subject_store_id    BIGINT,
    severity            TEXT        NOT NULL,
    severity_set_at     TIMESTAMPTZ,
    due_at              TIMESTAMPTZ NOT NULL,
    paused_at           TIMESTAMPTZ,
    version             BIGINT      NOT NULL DEFAULT 1,
    opened_at           TIMESTAMPTZ NOT NULL,
    decision            TEXT,
    decision_note       TEXT,
    decided_by_admin_id BIGINT,
    closed_at           TIMESTAMPTZ,
    CONSTRAINT cases_id_subject_store_key UNIQUE (id, subject_store_id),
    CONSTRAINT cases_target_kind_check CHECK (target_kind IN ('POST', 'COMMENT', 'FORUM_ENTRY', 'BUYER', 'REVIEW', 'CHAT_MESSAGE', 'REVIEW_REPLY', 'PRODUCT', 'STORE')),
    CONSTRAINT cases_subject_check CHECK (
        num_nonnulls(subject_buyer_id, subject_store_id) = 1 AND subject_buyer_id > 0 AND subject_store_id > 0
    ),
    CONSTRAINT cases_target_check CHECK (
        (target_kind = 'BUYER' AND content_id IS NULL AND subject_buyer_id IS NOT NULL)
        OR (target_kind = 'REVIEW' AND content_id IS NOT NULL AND subject_buyer_id IS NOT NULL)
        OR (target_kind = 'REVIEW_REPLY' AND content_id IS NOT NULL AND subject_store_id IS NOT NULL)
        OR (target_kind = 'PRODUCT' AND content_id IS NOT NULL AND subject_store_id IS NOT NULL)
        OR (target_kind = 'STORE' AND content_id IS NULL AND subject_store_id IS NOT NULL)
        OR (target_kind IN ('POST', 'COMMENT', 'FORUM_ENTRY', 'CHAT_MESSAGE') AND content_id IS NOT NULL)
    ),
    CONSTRAINT cases_severity_check CHECK (severity IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    CONSTRAINT cases_paused_check CHECK (paused_at IS NULL OR (closed_at IS NULL AND subject_store_id IS NOT NULL)),
    CONSTRAINT cases_version_check CHECK (version >= 1),
    CONSTRAINT cases_decision_check CHECK (decision IN ('VIOLATION', 'NO_VIOLATION')),
    CONSTRAINT cases_decided_by_check CHECK (decided_by_admin_id > 0),
    CONSTRAINT cases_closed_together_check CHECK (
        (decision IS NULL AND decided_by_admin_id IS NULL AND closed_at IS NULL)
        OR (decision IS NOT NULL AND decided_by_admin_id IS NOT NULL AND closed_at IS NOT NULL AND closed_at >= opened_at)
    ),
    CONSTRAINT cases_decision_note_check CHECK (decision_note IS NULL OR (decision IS NOT NULL AND char_length(decision_note) >= 1 AND char_length(decision_note) <= 2000 AND decision_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'))
);
CREATE UNIQUE INDEX cases_one_open_content ON moderation.cases (target_kind, content_id) WHERE closed_at IS NULL AND content_id IS NOT NULL;
CREATE UNIQUE INDEX cases_one_open_buyer ON moderation.cases (subject_buyer_id) WHERE closed_at IS NULL AND target_kind = 'BUYER';
CREATE UNIQUE INDEX cases_one_open_store ON moderation.cases (subject_store_id) WHERE closed_at IS NULL AND target_kind = 'STORE';
CREATE INDEX cases_due ON moderation.cases (due_at, id) WHERE closed_at IS NULL AND paused_at IS NULL;
CREATE INDEX cases_subject_buyer ON moderation.cases (subject_buyer_id, opened_at DESC, id DESC) WHERE subject_buyer_id IS NOT NULL;
CREATE INDEX cases_subject_store ON moderation.cases (subject_store_id, opened_at DESC, id DESC) WHERE subject_store_id IS NOT NULL;
CREATE INDEX cases_open_by_time ON moderation.cases (opened_at, id) WHERE closed_at IS NULL;
CREATE INDEX cases_by_time ON moderation.cases (opened_at DESC, id DESC);
CREATE INDEX cases_closed_by_time ON moderation.cases (closed_at) WHERE closed_at IS NOT NULL;

CREATE TABLE moderation.reports (
    id                UUID        PRIMARY KEY,
    case_id           UUID        NOT NULL REFERENCES moderation.cases (id),
    reporter_buyer_id BIGINT,
    reporter_store_id BIGINT,
    created_at        TIMESTAMPTZ NOT NULL,
    mark               TEXT,
    marked_at          TIMESTAMPTZ,
    marked_by_admin_id BIGINT,
    product_name       TEXT,
    store_name         TEXT,
    CONSTRAINT reports_mark_check CHECK (mark IN ('DUPLICATE', 'INSUFFICIENT', 'ABUSIVE')),
    CONSTRAINT reports_marked_together_check CHECK (num_nonnulls(mark, marked_at, marked_by_admin_id) IN (0, 3)),
    CONSTRAINT reports_marked_by_check CHECK (marked_by_admin_id > 0),
    CONSTRAINT reports_case_reporter_key UNIQUE (case_id, reporter_buyer_id),
    CONSTRAINT reports_case_store_reporter_key UNIQUE (case_id, reporter_store_id),
    CONSTRAINT reports_reporter_check CHECK (reporter_buyer_id > 0),
    CONSTRAINT reports_reporter_store_check CHECK (reporter_store_id > 0),
    CONSTRAINT reports_reporter_kind_check CHECK ((reporter_buyer_id IS NOT NULL) <> (reporter_store_id IS NOT NULL))
);
CREATE INDEX reports_case_time ON moderation.reports (case_id, created_at, id);
CREATE INDEX reports_reporter_time ON moderation.reports (reporter_buyer_id, created_at DESC, id DESC) WHERE reporter_buyer_id IS NOT NULL;
CREATE INDEX reports_store_reporter_time ON moderation.reports (reporter_store_id, created_at DESC, id DESC) WHERE reporter_store_id IS NOT NULL;

CREATE TABLE moderation.report_submissions (
    report_id            UUID        NOT NULL REFERENCES moderation.reports (id),
    seq                  SMALLINT    NOT NULL,
    category             TEXT        NOT NULL,
    description          TEXT,
    order_no             TEXT,
    evidence_owner_kind  TEXT,
    evidence_snapshot_id UUID,
    created_at           TIMESTAMPTZ NOT NULL,
    cleared_at           TIMESTAMPTZ,
    PRIMARY KEY (report_id, seq),
    CONSTRAINT report_submissions_seq_check CHECK (seq >= 0 AND seq <= 10),
    CONSTRAINT report_submissions_category_check CHECK (category IN (
        'FOOD_SAFETY', 'PROHIBITED_GOODS', 'UNLICENSED_SALE', 'MISLEADING_INFO', 'FAKE_CERTIFICATION', 'COUNTERFEIT',
        'IP_INFRINGEMENT', 'FRAUD', 'OFF_PLATFORM_TRADE', 'PRIVACY', 'IMPERSONATION', 'SPAM', 'HARASSMENT', 'HATE', 'SEXUAL_CONTENT', 'OTHER'
    )),
    CONSTRAINT report_submissions_description_check CHECK (description IS NULL OR (char_length(description) >= 1 AND char_length(description) <= 2000 AND description !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$')),
    CONSTRAINT report_submissions_order_no_check CHECK (order_no IS NULL OR (char_length(order_no) >= 1 AND char_length(order_no) <= 64 AND order_no !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$')),
    CONSTRAINT report_submissions_evidence_owner_kind_check CHECK (evidence_owner_kind IN ('SOCIAL', 'IM', 'REVIEW', 'BUYER', 'CATALOG', 'SELLER')),
    CONSTRAINT report_submissions_evidence_check CHECK ((evidence_owner_kind IS NULL) = (evidence_snapshot_id IS NULL)),
    CONSTRAINT report_submissions_first_evidence_check CHECK (seq > 0 OR evidence_snapshot_id IS NOT NULL),
    CONSTRAINT report_submissions_cleared_check CHECK (cleared_at IS NULL OR (description IS NULL AND order_no IS NULL))
);
CREATE INDEX report_submissions_evidence ON moderation.report_submissions (evidence_owner_kind, evidence_snapshot_id);
CREATE INDEX report_submissions_uncleared ON moderation.report_submissions (report_id) WHERE cleared_at IS NULL;

CREATE TABLE moderation.submission_evidence (
    report_id      UUID        NOT NULL,
    submission_seq SMALLINT    NOT NULL,
    position       SMALLINT    NOT NULL,
    asset_id       UUID,
    object_key     TEXT,
    cleared_at     TIMESTAMPTZ,
    PRIMARY KEY (report_id, submission_seq, position),
    CONSTRAINT submission_evidence_submission_fk FOREIGN KEY (report_id, submission_seq) REFERENCES moderation.report_submissions (report_id, seq),
    CONSTRAINT submission_evidence_position_check CHECK (position >= 0 AND position <= 4),
    CONSTRAINT submission_evidence_file_check CHECK (
        (cleared_at IS NULL AND asset_id IS NOT NULL AND object_key IS NOT NULL AND object_key <> '')
        OR (cleared_at IS NOT NULL AND asset_id IS NULL AND object_key IS NULL)
    )
);

CREATE TABLE moderation.report_requests (
    reporter_buyer_id BIGINT,
    reporter_store_id BIGINT,
    request_id        UUID   NOT NULL,
    report_id         UUID     NOT NULL,
    submission_seq    SMALLINT NOT NULL,
    request_hash      BYTEA  NOT NULL,
    CONSTRAINT report_requests_buyer_key UNIQUE (reporter_buyer_id, request_id),
    CONSTRAINT report_requests_store_key UNIQUE (reporter_store_id, request_id),
    CONSTRAINT report_requests_reporter_check CHECK (reporter_buyer_id > 0),
    CONSTRAINT report_requests_reporter_store_check CHECK (reporter_store_id > 0),
    CONSTRAINT report_requests_reporter_kind_check CHECK ((reporter_buyer_id IS NOT NULL) <> (reporter_store_id IS NOT NULL)),
    CONSTRAINT report_requests_hash_check CHECK (octet_length(request_hash) = 32),
    CONSTRAINT report_requests_submission_fkey FOREIGN KEY (report_id, submission_seq) REFERENCES moderation.report_submissions (report_id, seq)
);
CREATE INDEX report_requests_report ON moderation.report_requests (report_id);

CREATE TABLE moderation.reporter_daily_counts (
    reporter_buyer_id BIGINT,
    reporter_store_id BIGINT,
    day               DATE   NOT NULL,
    submitted         INT    NOT NULL,
    CONSTRAINT reporter_daily_counts_buyer_key UNIQUE (reporter_buyer_id),
    CONSTRAINT reporter_daily_counts_store_key UNIQUE (reporter_store_id),
    CONSTRAINT reporter_daily_counts_reporter_check CHECK (reporter_buyer_id > 0),
    CONSTRAINT reporter_daily_counts_reporter_store_check CHECK (reporter_store_id > 0),
    CONSTRAINT reporter_daily_counts_reporter_kind_check CHECK ((reporter_buyer_id IS NOT NULL) <> (reporter_store_id IS NOT NULL)),
    CONSTRAINT reporter_daily_counts_submitted_check CHECK (submitted >= 1 AND submitted <= 20)
);

CREATE TABLE moderation.store_cases (
    id                 UUID PRIMARY KEY,
    store_id           BIGINT NOT NULL,
    category           TEXT NOT NULL,
    severity           TEXT NOT NULL,
    version            BIGINT NOT NULL DEFAULT 1,
    opened_at          TIMESTAMPTZ NOT NULL,
    opened_by_admin_id BIGINT NOT NULL,
    closed_at          TIMESTAMPTZ,
    closed_by_admin_id BIGINT,
    close_reason       TEXT,
    decision           TEXT,
    decision_note      TEXT,
    updated_at         TIMESTAMPTZ NOT NULL,
    CONSTRAINT cases_report_key UNIQUE (id, store_id, category),
    CONSTRAINT cases_store_key UNIQUE (id, store_id),
    CONSTRAINT store_cases_category_check CHECK (category IN (
        'FOOD_SAFETY', 'PROHIBITED_GOODS', 'UNLICENSED_SALE', 'MISLEADING_INFO', 'FAKE_CERTIFICATION', 'COUNTERFEIT',
        'IP_INFRINGEMENT', 'FRAUD', 'OFF_PLATFORM_TRADE', 'PRIVACY', 'IMPERSONATION', 'PLATFORM_ABUSE', 'SPAM', 'HARASSMENT', 'HATE', 'SEXUAL_CONTENT'
    )),
    CONSTRAINT store_cases_severity_check CHECK (severity IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    CONSTRAINT store_cases_close_check CHECK ((
        (closed_at IS NULL AND closed_by_admin_id IS NULL AND close_reason IS NULL AND decision IS NULL AND decision_note IS NULL) OR
        (closed_at >= opened_at AND closed_by_admin_id > 0 AND close_reason = 'DECIDED' AND decision IN ('ACTION_TAKEN', 'NO_ACTION') AND
         (decision_note IS NULL OR char_length(decision_note) BETWEEN 1 AND 2000)) OR
        (closed_at >= opened_at AND closed_by_admin_id > 0 AND close_reason = 'NO_REPORTS' AND decision IS NULL AND decision_note IS NULL)
    ) IS TRUE),
    CONSTRAINT cases_decision_note_text_check CHECK (decision_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT cases_admin_check CHECK (opened_by_admin_id > 0),
    CONSTRAINT store_cases_version_check CHECK (version >= 1),
    CONSTRAINT cases_updated_check CHECK (updated_at >= opened_at)
);
CREATE UNIQUE INDEX store_cases_one_open ON moderation.store_cases (store_id, category) WHERE closed_at IS NULL;
CREATE INDEX store_cases_opened ON moderation.store_cases (opened_at DESC, id DESC);
CREATE INDEX store_cases_open ON moderation.store_cases (opened_at DESC, id DESC) WHERE closed_at IS NULL;
CREATE INDEX store_cases_closed ON moderation.store_cases (opened_at DESC, id DESC) WHERE closed_at IS NOT NULL;
CREATE INDEX store_cases_store ON moderation.store_cases (store_id, opened_at DESC, id DESC);

CREATE TABLE moderation.store_reports (
    id                    UUID PRIMARY KEY,
    store_id              BIGINT NOT NULL,
    product_id            TEXT,
    order_no              TEXT,
    category              TEXT NOT NULL,
    description           TEXT NOT NULL,
    reporter_buyer_id     BIGINT NOT NULL,
    case_id               UUID,
    assessed_category     TEXT,
    triaged_at            TIMESTAMPTZ,
    triaged_by_admin_id   BIGINT,
    outcome               TEXT,
    resolved_at           TIMESTAMPTZ,
    resolved_by_admin_id  BIGINT,
    resolution_note       TEXT,
    supplements_seen_seq  SMALLINT NOT NULL DEFAULT 0,
    version               BIGINT NOT NULL DEFAULT 1,
    created_at            TIMESTAMPTZ NOT NULL,
    updated_at            TIMESTAMPTZ NOT NULL,
    CONSTRAINT store_reports_category_check CHECK (category IN (
        'FOOD_SAFETY', 'PROHIBITED_GOODS', 'UNLICENSED_SALE', 'MISLEADING_INFO', 'FAKE_CERTIFICATION', 'COUNTERFEIT',
        'IP_INFRINGEMENT', 'FRAUD', 'OFF_PLATFORM_TRADE', 'PRIVACY', 'IMPERSONATION', 'OTHER'
    )),
    CONSTRAINT store_reports_outcome_check CHECK (outcome IN ('ACTION_TAKEN', 'NO_VIOLATION', 'INSUFFICIENT', 'DUPLICATE', 'ABUSIVE')),
    CONSTRAINT reports_description_check CHECK (char_length(description) BETWEEN 1 AND 2000),
    CONSTRAINT reports_product_id_check CHECK (char_length(product_id) BETWEEN 1 AND 64),
    CONSTRAINT reports_order_no_check CHECK (char_length(order_no) BETWEEN 1 AND 64),
    CONSTRAINT store_reports_reporter_check CHECK (reporter_buyer_id > 0),
    CONSTRAINT store_reports_triage_check CHECK (
        (case_id IS NULL) = (assessed_category IS NULL) AND (case_id IS NULL) = (triaged_at IS NULL) AND
        (triaged_at IS NULL) = (triaged_by_admin_id IS NULL) AND (triaged_at IS NULL OR triaged_at >= created_at)
    ),
    CONSTRAINT store_reports_resolved_check CHECK (
        (outcome IS NULL) = (resolved_at IS NULL) AND (resolved_at IS NULL) = (resolved_by_admin_id IS NULL) AND
        (resolution_note IS NULL OR (resolved_at IS NOT NULL AND char_length(resolution_note) BETWEEN 1 AND 2000)) AND
        (resolved_at IS NULL OR resolved_at >= created_at)
    ),
    CONSTRAINT store_reports_action_taken_check CHECK (outcome IS DISTINCT FROM 'ACTION_TAKEN' OR case_id IS NOT NULL),
    CONSTRAINT reports_admin_check CHECK (triaged_by_admin_id > 0 AND resolved_by_admin_id > 0),
    CONSTRAINT store_reports_counts_check CHECK (version >= 1),
    CONSTRAINT reports_supplements_seen_check CHECK (supplements_seen_seq BETWEEN 0 AND 10),
    CONSTRAINT reports_store_key UNIQUE (id, store_id),
    CONSTRAINT store_reports_case_fkey FOREIGN KEY (case_id, store_id, assessed_category) REFERENCES moderation.store_cases (id, store_id, category)
);
CREATE INDEX store_reports_created ON moderation.store_reports (created_at DESC, id DESC);
CREATE INDEX store_reports_store ON moderation.store_reports (store_id, created_at DESC, id DESC);
CREATE INDEX store_reports_reporter ON moderation.store_reports (reporter_buyer_id, created_at DESC, id DESC);
CREATE INDEX store_reports_awaiting_triage ON moderation.store_reports (created_at, id) WHERE case_id IS NULL AND outcome IS NULL;
CREATE INDEX store_reports_case ON moderation.store_reports (case_id, created_at, id) WHERE case_id IS NOT NULL;
CREATE UNIQUE INDEX store_reports_buyer_daily ON moderation.store_reports (
    reporter_buyer_id, store_id, category, ((created_at AT TIME ZONE 'Asia/Taipei')::date)
) WHERE outcome IS NULL;

CREATE TABLE moderation.report_supplements (
    id          UUID PRIMARY KEY,
    report_id   UUID NOT NULL REFERENCES moderation.store_reports (id),
    description TEXT NOT NULL,
    seq         SMALLINT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL,
    CONSTRAINT report_supplements_report_key UNIQUE (id, report_id),
    CONSTRAINT report_supplements_seq_key UNIQUE (id, report_id, seq),
    CONSTRAINT report_supplements_report_seq_key UNIQUE (report_id, seq),
    CONSTRAINT report_supplements_seq_check CHECK (seq BETWEEN 1 AND 10),
    CONSTRAINT report_supplements_description_check CHECK (char_length(description) BETWEEN 1 AND 2000)
);
CREATE INDEX report_supplements_report ON moderation.report_supplements (report_id, created_at, id);

CREATE TABLE moderation.report_evidence (
    report_id      UUID NOT NULL REFERENCES moderation.store_reports (id),
    submission_seq SMALLINT NOT NULL,
    position       INTEGER NOT NULL,
    supplement_id  UUID,
    asset_id       UUID NOT NULL,
    object_key     TEXT NOT NULL,
    PRIMARY KEY (report_id, submission_seq, position),
    CONSTRAINT report_evidence_submission_check CHECK (submission_seq BETWEEN 0 AND 10),
    CONSTRAINT report_evidence_position_check CHECK (position BETWEEN 0 AND 4),
    CONSTRAINT report_evidence_supplement_check CHECK ((submission_seq = 0) = (supplement_id IS NULL)),
    CONSTRAINT report_evidence_asset_check CHECK (object_key <> ''),
    CONSTRAINT report_evidence_supplement_fkey FOREIGN KEY (supplement_id, report_id, submission_seq) REFERENCES moderation.report_supplements (id, report_id, seq)
);

CREATE TABLE moderation.report_case_moves (
    id           UUID PRIMARY KEY,
    report_id    UUID NOT NULL,
    store_id     BIGINT NOT NULL,
    from_case_id UUID NOT NULL,
    to_case_id   UUID NOT NULL,
    admin_id     BIGINT NOT NULL,
    moved_at     TIMESTAMPTZ NOT NULL,
    CONSTRAINT report_case_moves_report_fkey FOREIGN KEY (report_id, store_id) REFERENCES moderation.store_reports (id, store_id),
    CONSTRAINT report_case_moves_from_fkey FOREIGN KEY (from_case_id, store_id) REFERENCES moderation.store_cases (id, store_id),
    CONSTRAINT report_case_moves_to_fkey FOREIGN KEY (to_case_id, store_id) REFERENCES moderation.store_cases (id, store_id),
    CONSTRAINT report_case_moves_distinct_check CHECK (from_case_id <> to_case_id),
    CONSTRAINT report_case_moves_admin_check CHECK (admin_id > 0)
);
CREATE INDEX report_case_moves_from ON moderation.report_case_moves (from_case_id, moved_at, id);
CREATE INDEX report_case_moves_to ON moderation.report_case_moves (to_case_id, moved_at, id);

CREATE TABLE moderation.case_inquiries (
    id                         UUID PRIMARY KEY,
    case_id                    UUID NOT NULL,
    store_id                   BIGINT NOT NULL,
    kind                       TEXT NOT NULL,
    message                    TEXT NOT NULL,
    created_at                 TIMESTAMPTZ NOT NULL,
    created_by_admin_id        BIGINT NOT NULL,
    due_at                     TIMESTAMPTZ NOT NULL,
    request_id                 UUID,
    request_hash               BYTEA,
    reply_body                 TEXT,
    reply_channel              TEXT,
    reply_received_at          TIMESTAMPTZ,
    reply_recorded_at          TIMESTAMPTZ,
    reply_recorded_by_admin_id BIGINT,
    replied_by_account_id      BIGINT,
    withdrawn_at               TIMESTAMPTZ,
    withdrawn_by_admin_id      BIGINT,
    withdraw_cause             TEXT,
    CONSTRAINT case_inquiries_case_fkey FOREIGN KEY (case_id, store_id) REFERENCES moderation.cases (id, subject_store_id),
    CONSTRAINT case_inquiries_kind_check CHECK (kind IN ('RECORDS', 'EXPLANATION')),
    CONSTRAINT case_inquiries_message_check CHECK (char_length(message) BETWEEN 1 AND 2000),
    CONSTRAINT case_inquiries_due_check CHECK (due_at > created_at),
    CONSTRAINT case_inquiries_request_check CHECK ((request_id IS NULL) = (request_hash IS NULL)),
    CONSTRAINT case_inquiries_request_key UNIQUE (created_by_admin_id, request_id),
    CONSTRAINT case_inquiries_reply_check CHECK ((
        (reply_body IS NULL AND reply_channel IS NULL AND reply_received_at IS NULL AND reply_recorded_at IS NULL
         AND reply_recorded_by_admin_id IS NULL AND replied_by_account_id IS NULL) OR
        (char_length(reply_body) >= 1 AND char_length(reply_body) <= 4000
         AND reply_received_at >= created_at AND reply_recorded_at >= reply_received_at AND (
            (reply_channel IN ('PHONE', 'EMAIL', 'MESSAGING', 'OTHER') AND reply_recorded_by_admin_id > 0 AND replied_by_account_id IS NULL) OR
            (reply_channel = 'SELLER_CENTER' AND replied_by_account_id > 0 AND reply_recorded_by_admin_id IS NULL)
         ))
    ) IS TRUE),
    CONSTRAINT case_inquiries_withdraw_check CHECK ((
        (withdrawn_at IS NULL AND withdrawn_by_admin_id IS NULL AND withdraw_cause IS NULL) OR
        (withdrawn_at >= created_at AND withdrawn_by_admin_id > 0 AND withdraw_cause IN ('ADMIN', 'CASE_CLOSED'))
    ) IS TRUE),
    CONSTRAINT case_inquiries_terminal_check CHECK (reply_received_at IS NULL OR withdrawn_at IS NULL),
    CONSTRAINT case_inquiries_admin_check CHECK (created_by_admin_id > 0)
);
CREATE UNIQUE INDEX case_inquiries_one_open ON moderation.case_inquiries (case_id) WHERE reply_received_at IS NULL AND withdrawn_at IS NULL;
CREATE INDEX case_inquiries_case ON moderation.case_inquiries (case_id, created_at, id);
CREATE INDEX case_inquiries_open_due ON moderation.case_inquiries (due_at, id) WHERE reply_received_at IS NULL AND withdrawn_at IS NULL;

CREATE TABLE moderation.case_inquiry_reply_evidence (
    inquiry_id UUID NOT NULL REFERENCES moderation.case_inquiries (id),
    position   INTEGER NOT NULL,
    asset_id   UUID NOT NULL,
    object_key TEXT NOT NULL,
    PRIMARY KEY (inquiry_id, position),
    CONSTRAINT case_inquiry_reply_evidence_position_check CHECK (position BETWEEN 0 AND 4),
    CONSTRAINT case_inquiry_reply_evidence_asset_check CHECK (object_key <> '')
);

CREATE TABLE moderation.violations (
    id                  UUID PRIMARY KEY,
    store_id            BIGINT,
    buyer_id            BIGINT,
    account_id          BIGINT NOT NULL,
    case_id             UUID REFERENCES moderation.cases (id),
    category            TEXT NOT NULL,
    severity            TEXT NOT NULL,
    escalated_from      TEXT,
    status              TEXT NOT NULL DEFAULT 'ENFORCED',
    origin_measure_id   UUID,
    hide_owner_kind     TEXT,
    hide_id             UUID,
    created_by_admin_id BIGINT NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    revoked_reason      TEXT,
    revoked_by_admin_id BIGINT,
    revoked_by_system_cause TEXT,
    revoked_at          TIMESTAMPTZ,
    revoked_cascade_from_measure_id UUID,
    revoke_note         TEXT,
    CONSTRAINT violations_revoke_note_check CHECK (
        revoke_note IS NULL OR (status = 'REVOKED' AND char_length(revoke_note) BETWEEN 1 AND 500 AND
        revoke_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$')
    ),
    CONSTRAINT violations_subject_check CHECK (num_nonnulls(store_id, buyer_id) = 1),
    CONSTRAINT violations_hide_check CHECK (
        (hide_owner_kind IS NULL) = (hide_id IS NULL) AND hide_owner_kind IN ('SOCIAL', 'REVIEW', 'IM') AND
        (hide_id IS NULL OR buyer_id IS NOT NULL)
    ),
    CONSTRAINT violations_origin_check CHECK (num_nonnulls(origin_measure_id, hide_id) = 1),
    CONSTRAINT violations_buyer_check CHECK (
        buyer_id IS NULL OR num_nonnulls(escalated_from, revoked_cascade_from_measure_id) = 0
    ),
    CONSTRAINT violations_hide_key UNIQUE (hide_owner_kind, hide_id),
    CONSTRAINT violations_category_check CHECK (category IN (
        'FOOD_SAFETY', 'PROHIBITED_GOODS', 'UNLICENSED_SALE', 'MISLEADING_INFO', 'FAKE_CERTIFICATION', 'COUNTERFEIT',
        'IP_INFRINGEMENT', 'FRAUD', 'OFF_PLATFORM_TRADE', 'PRIVACY', 'IMPERSONATION', 'PLATFORM_ABUSE', 'SPAM', 'HARASSMENT', 'HATE', 'SEXUAL_CONTENT'
    )),
    CONSTRAINT violations_severity_check CHECK (severity IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')),
    CONSTRAINT violations_status_check CHECK (status IN ('ENFORCED', 'REVOKED')),
    CONSTRAINT violations_revoked_reason_check CHECK (revoked_reason IN ('APPEAL_ACCEPTED', 'ADMIN_CORRECTION', 'EXTERNAL_DECISION', 'OTHER', 'CASCADED')),
    CONSTRAINT violations_escalation_check CHECK (escalated_from IS NULL OR (escalated_from = 'MEDIUM' AND severity = 'HIGH')),
    CONSTRAINT violations_revoked_check CHECK (
        (status = 'REVOKED') = (revoked_at IS NOT NULL) AND (revoked_at IS NULL) = (revoked_reason IS NULL) AND
        ((revoked_at IS NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 0) OR
         (revoked_at IS NOT NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 1)) AND
        (revoked_reason IS NOT NULL AND revoked_reason = 'CASCADED') IS NOT DISTINCT FROM (revoked_cascade_from_measure_id IS NOT NULL) AND
        (revoked_at IS NULL OR revoked_at >= created_at)
    ),
    CONSTRAINT violations_admin_check CHECK (
        created_by_admin_id > 0 AND (revoked_by_admin_id IS NULL OR revoked_by_admin_id > 0) AND
        revoked_by_system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH', 'MEASURE_ENDED')
    )
);
CREATE INDEX violations_buyer_hides ON moderation.violations (buyer_id, created_at DESC, id DESC) WHERE hide_id IS NOT NULL;
CREATE INDEX violations_case ON moderation.violations (case_id) WHERE case_id IS NOT NULL;
CREATE INDEX violations_created ON moderation.violations (created_at DESC, id DESC);
CREATE INDEX violations_store ON moderation.violations (store_id, created_at DESC, id DESC);
CREATE INDEX violations_account ON moderation.violations (account_id, created_at DESC, id DESC);
CREATE INDEX violations_escalation ON moderation.violations (account_id, created_at)
    WHERE store_id IS NOT NULL AND status = 'ENFORCED' AND COALESCE(escalated_from, severity) = 'MEDIUM';

CREATE TABLE moderation.finding_reports (
    violation_id UUID NOT NULL REFERENCES moderation.violations (id),
    report_id    UUID NOT NULL REFERENCES moderation.store_reports (id),
    PRIMARY KEY (violation_id, report_id)
);
CREATE INDEX finding_reports_report ON moderation.finding_reports (report_id);

CREATE TABLE moderation.finding_moderation_reports (
    violation_id UUID NOT NULL REFERENCES moderation.violations (id),
    report_id    UUID NOT NULL REFERENCES moderation.reports (id),
    PRIMARY KEY (violation_id, report_id)
);
CREATE INDEX finding_moderation_reports_report ON moderation.finding_moderation_reports (report_id);

CREATE TABLE moderation.authority_orders (
    id                     UUID PRIMARY KEY,
    agency                 TEXT NOT NULL,
    document_no            TEXT NOT NULL,
    received_at            TIMESTAMPTZ NOT NULL,
    kind                   TEXT NOT NULL,
    summary                TEXT NOT NULL,
    due_at                 TIMESTAMPTZ NOT NULL,
    hold_until             TIMESTAMPTZ NOT NULL,
    registered_at          TIMESTAMPTZ NOT NULL,
    registered_by_admin_id BIGINT NOT NULL,
    completed_at           TIMESTAMPTZ,
    completed_by_admin_id  BIGINT,
    resolution_summary     TEXT,
    version                BIGINT NOT NULL DEFAULT 1,
    request_id             UUID,
    request_hash           BYTEA,
    revoked_at             TIMESTAMPTZ,
    revoked_by_admin_id    BIGINT,
    revoke_reason          TEXT,
    CONSTRAINT authority_orders_kind_check CHECK (kind IN ('RESTRICT_PRODUCT', 'DATA_REQUEST', 'SUSPEND_ACCOUNT', 'OTHER')),
    CONSTRAINT authority_orders_text_check CHECK (
        ((char_length(agency) >= 1) AND (char_length(agency) <= 100)) AND ((char_length(document_no) >= 1) AND (char_length(document_no) <= 100)) AND ((char_length(summary) >= 1) AND (char_length(summary) <= 4000))),
    CONSTRAINT authority_orders_times_check CHECK (registered_at >= received_at AND due_at > received_at AND hold_until > received_at),
    CONSTRAINT authority_orders_complete_check CHECK ((
        (completed_at IS NULL AND completed_by_admin_id IS NULL AND resolution_summary IS NULL) OR
        (completed_at >= registered_at AND completed_by_admin_id > 0 AND char_length(resolution_summary) BETWEEN 1 AND 4000)) IS TRUE),
    CONSTRAINT authority_orders_request_check CHECK ((request_id IS NULL) = (request_hash IS NULL)),
    CONSTRAINT authority_orders_request_key UNIQUE (registered_by_admin_id, request_id),
    CONSTRAINT authority_orders_admin_check CHECK (registered_by_admin_id > 0),
    CONSTRAINT authority_orders_version_check CHECK (version >= 1),
    CONSTRAINT authority_orders_revoke_check CHECK ((
        (revoked_at IS NULL AND revoked_by_admin_id IS NULL AND revoke_reason IS NULL) OR
        (revoked_at >= registered_at AND revoked_by_admin_id > 0 AND char_length(revoke_reason) BETWEEN 1 AND 2000)) IS TRUE),
    CONSTRAINT authority_orders_revoke_reason_text_check CHECK (revoke_reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT authority_orders_terminal_check CHECK (completed_at IS NULL OR revoked_at IS NULL)
);
CREATE INDEX authority_orders_open_due ON moderation.authority_orders (due_at, id) WHERE completed_at IS NULL AND revoked_at IS NULL;
CREATE INDEX authority_orders_received ON moderation.authority_orders (received_at DESC, id DESC);

CREATE TABLE moderation.authority_order_targets (
    order_id                    UUID NOT NULL REFERENCES moderation.authority_orders (id),
    position                    SMALLINT NOT NULL,
    account_id                  BIGINT NOT NULL,
    store_id                    BIGINT,
    product_ids                 UUID[] NOT NULL DEFAULT '{}',
    notice                      TEXT,
    notified_at                 TIMESTAMPTZ,
    notice_note                 TEXT,
    recheck_on                  DATE,
    notice_recorded_at          TIMESTAMPTZ,
    notice_recorded_by_admin_id BIGINT,
    prev_position               SMALLINT GENERATED ALWAYS AS (CASE WHEN position > 0 THEN position - 1 END) STORED,
    PRIMARY KEY (order_id, position),
    CONSTRAINT authority_order_targets_prev_fkey FOREIGN KEY (order_id, prev_position) REFERENCES moderation.authority_order_targets (order_id, position),
    CONSTRAINT authority_order_targets_position_check CHECK (position BETWEEN 0 AND 19),
    CONSTRAINT authority_order_targets_products_check CHECK (cardinality(product_ids) <= 50),
    CONSTRAINT authority_order_targets_account_check CHECK (account_id > 0),
    CONSTRAINT authority_order_targets_notice_check CHECK ((
        (notice IS NULL AND notified_at IS NULL AND notice_note IS NULL AND recheck_on IS NULL AND notice_recorded_at IS NULL AND notice_recorded_by_admin_id IS NULL) OR
        (notice = 'NOTIFIED' AND notified_at IS NOT NULL AND recheck_on IS NULL AND notice_recorded_at IS NOT NULL AND notice_recorded_by_admin_id > 0) OR
        (notice = 'WITHHELD' AND notified_at IS NULL AND recheck_on IS NOT NULL AND notice_recorded_at IS NOT NULL AND notice_recorded_by_admin_id > 0) OR
        (notice = 'MEASURE_IS_NOTICE' AND notified_at IS NULL AND recheck_on IS NULL AND notice_recorded_at IS NOT NULL AND notice_recorded_by_admin_id > 0)) IS TRUE),
    CONSTRAINT authority_order_targets_note_check CHECK (notice_note IS NULL OR char_length(notice_note) BETWEEN 1 AND 2000)
);
CREATE UNIQUE INDEX authority_order_targets_unique ON moderation.authority_order_targets (order_id, account_id, store_id) NULLS NOT DISTINCT;
CREATE INDEX authority_order_targets_account ON moderation.authority_order_targets (account_id, order_id);
CREATE INDEX authority_order_targets_withheld ON moderation.authority_order_targets (recheck_on, order_id, position) WHERE notice = 'WITHHELD';

CREATE TABLE moderation.authority_order_prepurged_stores (
    order_id UUID NOT NULL REFERENCES moderation.authority_orders (id),
    store_id BIGINT NOT NULL,
    PRIMARY KEY (order_id, store_id)
);

CREATE TABLE moderation.authority_order_prepurged_accounts (
    order_id   UUID NOT NULL REFERENCES moderation.authority_orders (id),
    account_id BIGINT NOT NULL,
    PRIMARY KEY (order_id, account_id),
    CONSTRAINT authority_order_prepurged_accounts_account_check CHECK (account_id > 0)
);

CREATE TABLE moderation.authority_order_missing_evidence (
    order_id UUID NOT NULL REFERENCES moderation.authority_orders (id),
    product_id UUID NOT NULL,
    PRIMARY KEY (order_id, product_id)
);

CREATE TABLE moderation.authority_target_notice_history (
    order_id             UUID NOT NULL,
    position             SMALLINT NOT NULL,
    seq                  SMALLINT NOT NULL,
    notice               TEXT NOT NULL,
    notice_note          TEXT,
    recheck_on           DATE NOT NULL,
    recorded_at          TIMESTAMPTZ NOT NULL,
    recorded_by_admin_id BIGINT NOT NULL,
    replaced_at          TIMESTAMPTZ NOT NULL,
    replaced_by_admin_id BIGINT NOT NULL,
    PRIMARY KEY (order_id, position, seq),
    CONSTRAINT authority_target_notice_history_target_fkey FOREIGN KEY (order_id, position) REFERENCES moderation.authority_order_targets (order_id, position),
    CONSTRAINT authority_target_notice_history_notice_check CHECK (notice = 'WITHHELD' AND seq >= 1 AND replaced_at >= recorded_at),
    CONSTRAINT authority_target_notice_history_admin_check CHECK (recorded_by_admin_id > 0 AND replaced_by_admin_id > 0)
);

CREATE TABLE moderation.authority_order_hold_extensions (
    order_id   UUID NOT NULL REFERENCES moderation.authority_orders (id),
    seq        SMALLINT NOT NULL,
    from_until TIMESTAMPTZ NOT NULL,
    to_until   TIMESTAMPTZ NOT NULL,
    cause      TEXT NOT NULL,
    reason     TEXT,
    admin_id   BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (order_id, seq),
    CONSTRAINT authority_order_hold_extensions_order_check CHECK (to_until > from_until AND seq >= 1),
    CONSTRAINT authority_order_hold_extensions_cause_check CHECK ((
        (cause = 'ADMIN' AND char_length(reason) BETWEEN 1 AND 2000) OR (cause = 'DATA_PROVIDED' AND reason IS NULL)) IS TRUE),
    CONSTRAINT authority_order_hold_extensions_admin_check CHECK (admin_id > 0)
);

CREATE TABLE moderation.finding_authority_orders (
    violation_id UUID NOT NULL REFERENCES moderation.violations (id),
    order_id     UUID NOT NULL REFERENCES moderation.authority_orders (id),
    PRIMARY KEY (violation_id, order_id)
);
CREATE INDEX finding_authority_orders_order ON moderation.finding_authority_orders (order_id);

CREATE TABLE moderation.measures (
    id                  UUID PRIMARY KEY,
    account_id          BIGINT NOT NULL,
    store_id            BIGINT,
    buyer_id            BIGINT,
    kind                TEXT NOT NULL,
    basis               TEXT NOT NULL,
    risk_ground         TEXT,
    lead_finding_id     UUID,
    review_by           TIMESTAMPTZ,
    statement           TEXT NOT NULL,
    starts_at           TIMESTAMPTZ NOT NULL,
    ends_at             TIMESTAMPTZ,
    termination_ground  TEXT,
    derived_from_measure_id UUID REFERENCES moderation.measures (id),
    derivation          TEXT,
    source_case_id      UUID,
    status              TEXT NOT NULL DEFAULT 'ENFORCED',
    version             BIGINT NOT NULL DEFAULT 1,
    current_revision    INTEGER NOT NULL,
    request_id          UUID,
    request_hash        BYTEA,
    created_by_admin_id BIGINT,
    system_cause        TEXT,
    automated_detection BOOLEAN NOT NULL DEFAULT FALSE,
    automated_decision  TEXT NOT NULL DEFAULT 'NOT',
    created_at          TIMESTAMPTZ NOT NULL,
    updated_at          TIMESTAMPTZ NOT NULL,
    revoked_reason      TEXT,
    revoked_by_admin_id BIGINT,
    revoked_by_system_cause TEXT,
    revoked_at          TIMESTAMPTZ,
    revoked_cascade_from_measure_id UUID REFERENCES moderation.measures (id),
    source_authority_order_id UUID REFERENCES moderation.authority_orders (id),
    cancel_unshipped_orders BOOLEAN NOT NULL DEFAULT FALSE,
    end_notified_at     TIMESTAMPTZ,
    CONSTRAINT measures_end_notified_check CHECK (
        end_notified_at IS NULL OR (buyer_id IS NOT NULL AND kind IN ('BUYER_RESTRICTION', 'ACCOUNT_SUSPENSION'))
    ),
    CONSTRAINT measures_source_case_fkey FOREIGN KEY (source_case_id, store_id) REFERENCES moderation.store_cases (id, store_id),
    CONSTRAINT measures_kind_check CHECK (kind IN ('WARNING', 'SUSPENSION', 'TERMINATION', 'CONTENT_TAKEDOWN', 'BUYER_RESTRICTION', 'ACCOUNT_SUSPENSION')),
    CONSTRAINT measures_subject_check CHECK (
        num_nonnulls(store_id, buyer_id) = 1 AND (
            (store_id IS NOT NULL AND kind IN ('WARNING', 'SUSPENSION', 'TERMINATION', 'CONTENT_TAKEDOWN')) OR
            (buyer_id IS NOT NULL AND kind IN ('WARNING', 'BUYER_RESTRICTION', 'ACCOUNT_SUSPENSION') AND basis = 'VIOLATION' AND
             NOT cancel_unshipped_orders AND
             num_nonnulls(termination_ground, risk_ground, review_by, derived_from_measure_id, derivation, system_cause, source_case_id,
                          revoked_cascade_from_measure_id) = 0)
        )
    ),
    CONSTRAINT measures_basis_value_check CHECK (basis IN ('VIOLATION', 'RISK', 'CONTRACT')),
    CONSTRAINT measures_termination_ground_check CHECK (termination_ground IN (
        'NOTICE', 'MATERIAL_BREACH', 'CEASED_BUSINESS', 'DISSOLUTION', 'BANKRUPTCY', 'LICENSE_REVOKED', 'FOOD_SAFETY_INCIDENT', 'FRAUD',
        'PLATFORM_SECURITY', 'OTHER_SERIOUS', 'LINKED_ACCOUNT'
    )),
    CONSTRAINT measures_termination_check CHECK ((kind = 'TERMINATION') = (termination_ground IS NOT NULL)),
    CONSTRAINT measures_contract_check CHECK (
        basis <> 'CONTRACT' OR kind = 'TERMINATION' OR (kind = 'CONTENT_TAKEDOWN' AND derivation IS NOT DISTINCT FROM 'CONTENT_MATCH')
    ),
    CONSTRAINT measures_ground_basis_check CHECK (termination_ground NOT IN ('NOTICE', 'LINKED_ACCOUNT') OR basis = 'CONTRACT'),
    CONSTRAINT measures_breach_check CHECK (termination_ground <> 'MATERIAL_BREACH' OR basis = 'VIOLATION'),
    CONSTRAINT measures_derivation_check CHECK (
        (derived_from_measure_id IS NULL) = (derivation IS NULL) AND
        derivation IN ('LINKED_ACCOUNT', 'CONTENT_MATCH') AND
        (derivation IS NOT DISTINCT FROM 'LINKED_ACCOUNT') = (termination_ground IS NOT DISTINCT FROM 'LINKED_ACCOUNT') AND
        (derivation IS DISTINCT FROM 'CONTENT_MATCH' OR kind = 'CONTENT_TAKEDOWN')
    ),
    CONSTRAINT measures_starts_check CHECK (
        starts_at >= created_at AND
        (kind = 'TERMINATION' OR starts_at = created_at) AND
        (termination_ground IS DISTINCT FROM 'NOTICE' OR starts_at = created_at + INTERVAL '720 hours') AND
        (termination_ground IS NULL OR termination_ground = 'NOTICE' OR starts_at = created_at)
    ),
    CONSTRAINT measures_ends_check CHECK (ends_at IS NULL OR ends_at > created_at),
    CONSTRAINT measures_risk_ground_check CHECK (risk_ground IN (
        'TRANSACTION', 'FOOD_SAFETY', 'FRAUD', 'PERSONAL_DATA', 'INFRINGEMENT', 'SECURITY', 'FULFILLMENT', 'EXTERNAL_ORDER'
    )),
    CONSTRAINT measures_status_check CHECK (status IN ('ENFORCED', 'REVOKED')),
    CONSTRAINT measures_version_check CHECK (version >= 1),
    CONSTRAINT measures_revision_check CHECK (current_revision >= 1),
    CONSTRAINT measures_basis_check CHECK (
        (basis = 'RISK') = (risk_ground IS NOT NULL) AND (basis = 'VIOLATION') = (lead_finding_id IS NOT NULL) AND
        (basis = 'RISK') = (review_by IS NOT NULL) AND (basis <> 'RISK' OR kind = 'SUSPENSION')
    ),
    CONSTRAINT measures_review_check CHECK (review_by IS NULL OR review_by > created_at),
    CONSTRAINT measures_statement_check CHECK (char_length(statement) >= 1 AND char_length(statement) <= 2000 AND statement !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT measures_takedown_check CHECK (
        kind <> 'CONTENT_TAKEDOWN' OR ((basis = 'VIOLATION' OR (basis = 'CONTRACT' AND derivation IS NOT DISTINCT FROM 'CONTENT_MATCH')) AND starts_at = created_at AND ends_at IS NULL)
    ),
    CONSTRAINT measures_period_check CHECK (
        (kind <> 'WARNING' OR ends_at IS NULL) AND (basis <> 'VIOLATION' OR kind <> 'SUSPENSION' OR ends_at IS NOT NULL)
    ),
    CONSTRAINT measures_request_check CHECK (
        (request_id IS NULL) = (request_hash IS NULL) AND (request_hash IS NULL OR octet_length(request_hash) = 32)
    ),
    CONSTRAINT measures_system_cause_check CHECK (system_cause IN ('CONTENT_MATCH')),
    CONSTRAINT measures_system_request_check CHECK (system_cause IS NULL OR request_id IS NOT NULL),
    CONSTRAINT measures_automated_check CHECK (
        (system_cause IS NOT NULL AND automated_detection AND automated_decision IN ('FULLY', 'PARTIALLY')) OR
        (system_cause IS NULL AND automated_decision = 'NOT')
    ),
    CONSTRAINT measures_revoked_reason_check CHECK (revoked_reason IN (
        'APPEAL_ACCEPTED', 'ADMIN_CORRECTION', 'EXTERNAL_DECISION', 'OTHER', 'CASCADED'
    )),
    CONSTRAINT measures_revoked_check CHECK (
        (status = 'REVOKED') = (revoked_at IS NOT NULL) AND (revoked_at IS NULL) = (revoked_reason IS NULL) AND
        ((revoked_at IS NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 0) OR
         (revoked_at IS NOT NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 1)) AND
        (revoked_reason IS NOT NULL AND revoked_reason = 'CASCADED') IS NOT DISTINCT FROM (revoked_cascade_from_measure_id IS NOT NULL) AND
        (revoked_at IS NULL OR revoked_at >= created_at)
    ),
    CONSTRAINT measures_admin_check CHECK (
        num_nonnulls(created_by_admin_id, system_cause) = 1 AND
        (created_by_admin_id IS NULL OR created_by_admin_id > 0) AND
        (revoked_by_admin_id IS NULL OR revoked_by_admin_id > 0) AND
        revoked_by_system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH', 'MEASURE_ENDED')
    ),
    CONSTRAINT measures_id_basis_key UNIQUE (id, basis),
    CONSTRAINT measures_cancel_unshipped_check CHECK (kind = 'TERMINATION' OR NOT cancel_unshipped_orders)
);
CREATE UNIQUE INDEX measures_request_admin ON moderation.measures (created_by_admin_id, request_id) WHERE system_cause IS NULL;
CREATE UNIQUE INDEX measures_request_system ON moderation.measures (system_cause, request_id) WHERE system_cause IS NOT NULL;

CREATE TABLE moderation.case_measures (
    case_id            UUID        NOT NULL REFERENCES moderation.cases (id),
    measure_id         UUID        NOT NULL REFERENCES moderation.measures (id),
    relation           TEXT        NOT NULL,
    linked_by_admin_id BIGINT      NOT NULL,
    linked_at          TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (case_id, measure_id),
    CONSTRAINT case_measures_relation_check CHECK (relation IN ('CREATED', 'REUSED', 'LINKED')),
    CONSTRAINT case_measures_admin_check CHECK (linked_by_admin_id > 0)
);
CREATE UNIQUE INDEX case_measures_one_creator ON moderation.case_measures (measure_id) WHERE relation = 'CREATED';
CREATE INDEX case_measures_measure ON moderation.case_measures (measure_id);
CREATE INDEX measures_account ON moderation.measures (account_id, created_at DESC, id DESC);
CREATE INDEX measures_buyer ON moderation.measures (buyer_id, created_at DESC, id DESC);
CREATE INDEX measures_created ON moderation.measures (created_at DESC, id DESC);
CREATE INDEX measures_enforced_suspension ON moderation.measures (account_id, starts_at, ends_at) WHERE status = 'ENFORCED' AND kind IN ('SUSPENSION', 'TERMINATION');
CREATE INDEX measures_active_timed ON moderation.measures (ends_at, starts_at) WHERE status = 'ENFORCED' AND kind IN ('SUSPENSION', 'TERMINATION') AND ends_at IS NOT NULL;
CREATE INDEX measures_active_open ON moderation.measures (starts_at) WHERE status = 'ENFORCED' AND kind IN ('SUSPENSION', 'TERMINATION') AND ends_at IS NULL;
CREATE INDEX measures_source ON moderation.measures (derived_from_measure_id) WHERE derived_from_measure_id IS NOT NULL;
CREATE INDEX measures_source_case ON moderation.measures (source_case_id) WHERE source_case_id IS NOT NULL;
CREATE INDEX measures_source_authority_order ON moderation.measures (source_authority_order_id) WHERE source_authority_order_id IS NOT NULL;
CREATE UNIQUE INDEX measures_id_status ON moderation.measures (id, status);
CREATE UNIQUE INDEX measures_linked_source ON moderation.measures (derived_from_measure_id, account_id) WHERE derivation = 'LINKED_ACCOUNT' AND status = 'ENFORCED';
CREATE INDEX measures_review ON moderation.measures (review_by) WHERE status = 'ENFORCED' AND basis = 'RISK';
CREATE INDEX measures_end_notice ON moderation.measures (ends_at, id) WHERE buyer_id IS NOT NULL AND status = 'ENFORCED' AND end_notified_at IS NULL;

CREATE TABLE moderation.measure_findings (
    measure_id   UUID NOT NULL REFERENCES moderation.measures (id),
    violation_id UUID NOT NULL REFERENCES moderation.violations (id),
    PRIMARY KEY (measure_id, violation_id)
);
CREATE INDEX measure_findings_violation ON moderation.measure_findings (violation_id);

CREATE TABLE moderation.measure_contents (
    measure_id   UUID NOT NULL REFERENCES moderation.measures (id),
    content_kind TEXT NOT NULL,
    content_id   UUID NOT NULL,
    measure_status TEXT NOT NULL DEFAULT 'ENFORCED',
    evidence_owner_kind TEXT,
    evidence_snapshot_id UUID,
    PRIMARY KEY (measure_id, content_kind, content_id),
    CONSTRAINT measure_contents_measure_status_fkey FOREIGN KEY (measure_id, measure_status) REFERENCES moderation.measures (id, status) ON UPDATE CASCADE,
    CONSTRAINT measure_contents_content_kind_check CHECK (content_kind IN ('POST', 'COMMENT', 'FORUM_ENTRY', 'CHAT_MESSAGE', 'REVIEW_REPLY', 'PRODUCT')),
    CONSTRAINT measure_contents_evidence_ref_check CHECK (
        (evidence_owner_kind IS NULL) = (evidence_snapshot_id IS NULL)
        AND (
            evidence_owner_kind IS NULL
            OR (content_kind IN ('POST', 'COMMENT', 'FORUM_ENTRY') AND evidence_owner_kind = 'SOCIAL')
            OR (content_kind = 'CHAT_MESSAGE' AND evidence_owner_kind = 'IM')
            OR (content_kind = 'REVIEW_REPLY' AND evidence_owner_kind = 'REVIEW')
            OR (content_kind = 'PRODUCT' AND evidence_owner_kind = 'CATALOG')
        )
    )
);
CREATE UNIQUE INDEX measure_contents_one_enforced ON moderation.measure_contents (content_kind, content_id) WHERE measure_status = 'ENFORCED';

CREATE TABLE moderation.measure_revisions (
    measure_id          UUID NOT NULL REFERENCES moderation.measures (id),
    revision            INTEGER NOT NULL,
    statement TEXT NOT NULL,
    ends_at             TIMESTAMPTZ,
    admin_id            BIGINT,
    system_cause        TEXT,
    created_at          TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (measure_id, revision),
    CONSTRAINT measure_revisions_revision_check CHECK (revision >= 1),
    CONSTRAINT measure_revisions_statement_check CHECK (char_length(statement) >= 1 AND char_length(statement) <= 2000 AND statement !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT measure_revisions_admin_check CHECK (admin_id > 0),
    CONSTRAINT measure_revisions_system_cause_check CHECK (system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH', 'ACCOUNT_DELETED')),
    CONSTRAINT measure_revisions_author_check CHECK ((system_cause IS NULL) = (admin_id IS NOT NULL))
);
ALTER TABLE moderation.measures
    ADD CONSTRAINT measures_current_revision_fkey FOREIGN KEY (id, current_revision)
        REFERENCES moderation.measure_revisions (measure_id, revision) DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT measures_lead_finding_fkey FOREIGN KEY (id, lead_finding_id)
        REFERENCES moderation.measure_findings (measure_id, violation_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE moderation.violations
    ADD CONSTRAINT violations_origin_measure_fkey FOREIGN KEY (origin_measure_id, id)
        REFERENCES moderation.measure_findings (measure_id, violation_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE moderation.violations
    ADD CONSTRAINT violations_revoked_cascade_from_measure_fkey FOREIGN KEY (revoked_cascade_from_measure_id)
        REFERENCES moderation.measures (id);

CREATE TABLE moderation.governance_notes (
    note_id       UUID PRIMARY KEY,
    measure_id    UUID REFERENCES moderation.measures (id),
    case_id       UUID REFERENCES moderation.cases (id),
    admin_id      BIGINT NOT NULL,
    body          TEXT NOT NULL,
    severity_from TEXT,
    severity_to   TEXT,
    created_at    TIMESTAMPTZ NOT NULL,
    CONSTRAINT governance_notes_body_check CHECK (char_length(body) BETWEEN 1 AND 2000),
    CONSTRAINT governance_notes_admin_check CHECK (admin_id > 0),
    CONSTRAINT governance_notes_owner_check CHECK (num_nonnulls(case_id, measure_id) = 1),
    CONSTRAINT governance_notes_severity_check CHECK (
        (severity_from IS NULL) = (severity_to IS NULL) AND
        (severity_from IS NULL OR (
            case_id IS NOT NULL AND severity_from <> severity_to AND
            severity_from IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL') AND severity_to IN ('LOW', 'MEDIUM', 'HIGH', 'CRITICAL')
        ))
    )
);
CREATE INDEX governance_notes_measure ON moderation.governance_notes (measure_id, created_at, note_id);
CREATE INDEX governance_notes_case ON moderation.governance_notes (case_id, created_at, note_id) WHERE case_id IS NOT NULL;

CREATE TABLE moderation.measure_requests (
    id                  UUID PRIMARY KEY,
    measure_id          UUID,
    hide_violation_id   UUID REFERENCES moderation.violations (id),
    buyer_id            BIGINT,
    request_id          UUID,
    kind                TEXT NOT NULL,
    state               TEXT NOT NULL,
    reason              TEXT NOT NULL,
    revision            INTEGER,
    submitted_at        TIMESTAMPTZ NOT NULL,
    decision_reason     TEXT,
    decided_by_admin_id BIGINT,
    decided_at          TIMESTAMPTZ,
    basis               TEXT,
    close_cause         TEXT,
    CONSTRAINT measure_requests_subject_check CHECK (
        num_nonnulls(measure_id, hide_violation_id) = 1 AND
        (measure_id IS NULL) = (basis IS NULL) AND (measure_id IS NULL) = (revision IS NULL) AND
        (hide_violation_id IS NULL OR buyer_id IS NOT NULL) AND
        (request_id IS NULL OR buyer_id IS NOT NULL)
    ),
    CONSTRAINT measure_requests_measure_basis_fkey FOREIGN KEY (measure_id, basis) REFERENCES moderation.measures (id, basis) ON UPDATE CASCADE,
    CONSTRAINT measure_requests_revision_fkey FOREIGN KEY (measure_id, revision)
        REFERENCES moderation.measure_revisions (measure_id, revision),
    CONSTRAINT measure_requests_kind_check CHECK (kind IN ('APPEAL', 'REMEDIATION')),
    CONSTRAINT measure_requests_state_check CHECK (state IN ('PENDING', 'ACCEPTED', 'REJECTED', 'CLOSED')),
    CONSTRAINT measure_requests_close_cause_check CHECK (close_cause IN ('REVOKED', 'ENDED')),
    CONSTRAINT measure_requests_remediation_basis_check CHECK (kind <> 'REMEDIATION' OR basis IS NOT DISTINCT FROM 'RISK'),
    CONSTRAINT measure_requests_reason_check CHECK (char_length(reason) >= 1 AND char_length(reason) <= 2000 AND reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT measure_requests_decision_reason_text_check CHECK (decision_reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT measure_requests_decision_check CHECK (
        (state = 'PENDING' AND decision_reason IS NULL AND decided_by_admin_id IS NULL AND decided_at IS NULL AND close_cause IS NULL) OR
        (state IN ('ACCEPTED', 'REJECTED') AND decision_reason IS NOT NULL AND char_length(decision_reason) BETWEEN 1 AND 2000 AND
         decided_by_admin_id IS NOT NULL AND decided_by_admin_id > 0 AND decided_at IS NOT NULL AND decided_at >= submitted_at AND
         close_cause IS NULL) OR
        (state = 'CLOSED' AND decision_reason IS NULL AND close_cause IS NOT NULL AND (decided_by_admin_id IS NULL OR decided_by_admin_id > 0) AND
         decided_at IS NOT NULL AND decided_at >= submitted_at)
    )
);
CREATE UNIQUE INDEX measure_requests_one_appeal ON moderation.measure_requests (measure_id) WHERE kind = 'APPEAL';
CREATE UNIQUE INDEX measure_requests_one_pending ON moderation.measure_requests (measure_id) WHERE state = 'PENDING';
CREATE UNIQUE INDEX measure_requests_one_hide_appeal ON moderation.measure_requests (hide_violation_id) WHERE kind = 'APPEAL' AND hide_violation_id IS NOT NULL;
CREATE UNIQUE INDEX measure_requests_one_hide_pending ON moderation.measure_requests (hide_violation_id) WHERE state = 'PENDING' AND hide_violation_id IS NOT NULL;
CREATE UNIQUE INDEX measure_requests_buyer_request ON moderation.measure_requests (buyer_id, request_id) WHERE request_id IS NOT NULL;
CREATE INDEX measure_requests_pending ON moderation.measure_requests (submitted_at, id) WHERE state = 'PENDING';

CREATE TABLE moderation.match_reviews (
    id                     UUID PRIMARY KEY,
    match_event_id         UUID NOT NULL UNIQUE,
    store_id               BIGINT NOT NULL,
    account_id             BIGINT NOT NULL,
    source_measure_id      UUID NOT NULL REFERENCES moderation.measures (id),
    content_kind           TEXT NOT NULL,
    content_id             UUID NOT NULL,
    evidence_owner_kind    TEXT,
    evidence_snapshot_id   UUID,
    measure_id             UUID REFERENCES moderation.measures (id),
    status                 TEXT NOT NULL DEFAULT 'OPEN',
    version                BIGINT NOT NULL DEFAULT 1,
    opened_at              TIMESTAMPTZ NOT NULL,
    due_at                 TIMESTAMPTZ NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL,
    updated_at             TIMESTAMPTZ NOT NULL,
    closed_at              TIMESTAMPTZ,
    closed_by_admin_id     BIGINT,
    closed_by_system_cause TEXT,
    CONSTRAINT match_reviews_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_reviews_evidence_ref_check CHECK (
        (evidence_owner_kind IS NULL) = (evidence_snapshot_id IS NULL)
        AND (
            evidence_owner_kind IS NULL
            OR (content_kind = 'POST' AND evidence_owner_kind = 'SOCIAL')
            OR (content_kind = 'PRODUCT' AND evidence_owner_kind = 'CATALOG')
        )
    ),
    CONSTRAINT match_reviews_status_check CHECK (status IN ('OPEN', 'RELEASED', 'CONFIRMED', 'VOIDED')),
    CONSTRAINT match_reviews_version_check CHECK (version >= 1),
    CONSTRAINT match_reviews_opened_check CHECK (opened_at >= created_at AND due_at > opened_at),
    CONSTRAINT match_reviews_closed_check CHECK ((status = 'OPEN') = (closed_at IS NULL) AND (closed_at IS NULL OR closed_at >= opened_at)),
    CONSTRAINT match_reviews_actor_check CHECK (
        (status = 'OPEN' AND closed_by_admin_id IS NULL AND closed_by_system_cause IS NULL) OR
        (status IN ('RELEASED', 'CONFIRMED') AND closed_by_admin_id IS NOT NULL AND closed_by_system_cause IS NULL) OR
        (status = 'VOIDED' AND num_nonnulls(closed_by_admin_id, closed_by_system_cause) = 1)
    ),
    CONSTRAINT match_reviews_admin_check CHECK (
        (closed_by_admin_id IS NULL OR closed_by_admin_id > 0) AND
        closed_by_system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH', 'MEASURE_ENDED')
    ),
    CONSTRAINT match_reviews_confirmed_measure_check CHECK (status <> 'CONFIRMED' OR measure_id IS NOT NULL)
);
CREATE UNIQUE INDEX match_reviews_measure ON moderation.match_reviews (measure_id) WHERE measure_id IS NOT NULL;
CREATE INDEX match_reviews_open_due ON moderation.match_reviews (due_at, opened_at, id) WHERE status = 'OPEN';
CREATE UNIQUE INDEX match_reviews_open_content ON moderation.match_reviews (content_kind, content_id) WHERE status = 'OPEN';
CREATE INDEX match_reviews_source_measure ON moderation.match_reviews (source_measure_id) WHERE status = 'OPEN';

CREATE TABLE moderation.measure_request_evidence (
    request_id UUID NOT NULL REFERENCES moderation.measure_requests (id),
    position   INTEGER NOT NULL,
    asset_id   UUID NOT NULL,
    object_key TEXT NOT NULL,
    PRIMARY KEY (request_id, position),
    CONSTRAINT measure_request_evidence_position_check CHECK (position >= 0 AND position < 5),
    CONSTRAINT measure_request_evidence_asset_check CHECK (object_key <> '')
);

CREATE TABLE moderation.evidence_accesses (
    access_id      UUID PRIMARY KEY,
    report_id      UUID,
    submission_seq SMALLINT,
    request_id     UUID,
    inquiry_id     UUID,
    position       INTEGER NOT NULL,
    admin_id       BIGINT NOT NULL,
    accessed_at    TIMESTAMPTZ NOT NULL,
    CONSTRAINT evidence_accesses_report_fkey FOREIGN KEY (report_id, submission_seq, position) REFERENCES moderation.submission_evidence (report_id, submission_seq, position),
    CONSTRAINT evidence_accesses_seq_check CHECK ((report_id IS NULL) = (submission_seq IS NULL)),
    CONSTRAINT evidence_accesses_request_fkey FOREIGN KEY (request_id, position) REFERENCES moderation.measure_request_evidence (request_id, position),
    CONSTRAINT evidence_accesses_inquiry_fkey FOREIGN KEY (inquiry_id, position) REFERENCES moderation.case_inquiry_reply_evidence (inquiry_id, position),
    CONSTRAINT evidence_accesses_owner_check CHECK (num_nonnulls(report_id, request_id, inquiry_id) = 1),
    CONSTRAINT evidence_accesses_admin_check CHECK (admin_id > 0)
);
CREATE INDEX evidence_accesses_report ON moderation.evidence_accesses (report_id, accessed_at DESC) WHERE report_id IS NOT NULL;
CREATE INDEX evidence_accesses_request ON moderation.evidence_accesses (request_id, accessed_at DESC) WHERE request_id IS NOT NULL;
CREATE INDEX evidence_accesses_inquiry ON moderation.evidence_accesses (inquiry_id, accessed_at DESC) WHERE inquiry_id IS NOT NULL;

CREATE TABLE moderation.measure_linked_reviews (
    measure_id           UUID NOT NULL REFERENCES moderation.measures (id),
    account_id           BIGINT NOT NULL,
    reviewed_at          TIMESTAMPTZ NOT NULL,
    reviewed_by_admin_id BIGINT NOT NULL,
    PRIMARY KEY (measure_id, account_id),
    CONSTRAINT measure_linked_reviews_admin_check CHECK (reviewed_by_admin_id > 0)
);
