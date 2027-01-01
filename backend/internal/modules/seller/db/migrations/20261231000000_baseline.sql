
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA seller;

CREATE TABLE seller.stores (
    store_id             UUID PRIMARY KEY,
    store_code           BIGINT NOT NULL,
    account_id           UUID NOT NULL,
    status               TEXT NOT NULL DEFAULT 'ACTIVE',
    version              BIGINT NOT NULL DEFAULT 1,
    store_name           TEXT,
    currency             TEXT NOT NULL,
    description          TEXT,
    logo_key             TEXT,
    logo_asset_id        UUID,
    cover_key            TEXT,
    cover_asset_id       UUID,
    contact_phone        TEXT,
    contact_name         TEXT,
    contact_mobile       TEXT,
    support_email        TEXT,
    region_code           TEXT,
    postal_code           TEXT,
    administrative_area   TEXT,
    locality              TEXT,
    address_line1         TEXT,
    address_line2         TEXT,
    prize                TEXT,
    website_url          TEXT,
    onboarding_completed BOOLEAN NOT NULL DEFAULT false,
    created_at           TIMESTAMPTZ NOT NULL,
    updated_at           TIMESTAMPTZ NOT NULL,
    public_updated_at    TIMESTAMPTZ,
    pii_purged_at        TIMESTAMPTZ,
    first_exposed_at     TIMESTAMPTZ,
    current_closed_at    TIMESTAMPTZ,
    retired_at           TIMESTAMPTZ,
    suspension_id        UUID,
    CONSTRAINT stores_status_check CHECK (status IN ('ACTIVE', 'CLOSING', 'CLOSED')),
    CONSTRAINT stores_closed_images_check CHECK (retired_at IS NULL OR (logo_key IS NULL AND cover_key IS NULL)),
    CONSTRAINT stores_retired_check CHECK (
        retired_at IS NULL OR (status = 'CLOSED' AND description IS NULL AND prize IS NULL AND website_url IS NULL)
    ),
    CONSTRAINT stores_pii_purged_check CHECK (
        (pii_purged_at IS NULL AND store_name IS NOT NULL) OR
        (pii_purged_at IS NOT NULL AND retired_at IS NOT NULL AND status = 'CLOSED' AND
         store_name IS NULL AND contact_phone IS NULL AND contact_name IS NULL AND contact_mobile IS NULL AND
         support_email IS NULL AND region_code IS NULL AND postal_code IS NULL AND administrative_area IS NULL AND
         locality IS NULL AND address_line1 IS NULL AND address_line2 IS NULL)
    ),
    CONSTRAINT stores_current_closure_check CHECK ((status = 'CLOSED') = (current_closed_at IS NOT NULL)),
    CONSTRAINT stores_version_check CHECK (version >= 1),
    CONSTRAINT stores_currency_check CHECK (currency IN ('TWD')),
    CONSTRAINT stores_store_code_check CHECK (store_code BETWEEN 1 AND 9999999999),
    CONSTRAINT stores_store_name_check CHECK (
        char_length(store_name) >= 1 AND char_length(store_name) <= 100 AND
        store_name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'
    ),
    CONSTRAINT stores_description_check CHECK (char_length(description) BETWEEN 1 AND 2000),
    CONSTRAINT stores_images_check CHECK (logo_key <> '' AND cover_key <> ''),
    CONSTRAINT stores_image_assets_check CHECK ((logo_key IS NULL) = (logo_asset_id IS NULL) AND (cover_key IS NULL) = (cover_asset_id IS NULL)),
    CONSTRAINT stores_contact_phone_check CHECK (contact_phone ~ '^0[0-9]{8,9}$'),
    CONSTRAINT stores_contact_name_check CHECK (char_length(contact_name) >= 1 AND char_length(contact_name) <= 50 AND contact_name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT stores_contact_mobile_check CHECK (contact_mobile ~ '^09[0-9]{8}$'),
    CONSTRAINT stores_support_email_check CHECK (
        char_length(support_email) <= 254 AND support_email = lower(support_email) AND support_email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'
    ),
    CONSTRAINT stores_address_group_check CHECK (
        (region_code IS NULL) = (postal_code IS NULL) AND (region_code IS NULL) = (administrative_area IS NULL) AND
        (region_code IS NULL) = (locality IS NULL) AND (region_code IS NOT NULL OR address_line1 IS NULL)
    ),
    CONSTRAINT stores_region_code_check CHECK (region_code = 'TW'),
    CONSTRAINT stores_tw_check CHECK (
        region_code <> 'TW' OR (administrative_area ~ '^[0-9]{5}$' AND locality ~ '^[0-9]{8}$' AND
                                left(locality, 5) = administrative_area AND postal_code ~ '^[0-9]{3}$')
    ),
    CONSTRAINT stores_address_line1_check CHECK (char_length(address_line1) BETWEEN 1 AND 255),
    CONSTRAINT stores_address_line2_check CHECK (address_line2 IS NULL OR (char_length(address_line2) >= 1 AND char_length(address_line2) <= 255 AND address_line1 IS NOT NULL)),
    CONSTRAINT stores_prize_check CHECK (char_length(prize) BETWEEN 1 AND 255),
    CONSTRAINT stores_website_url_check CHECK (website_url ~ '^https?://[^/?#]+' AND char_length(website_url) <= 500),
    CONSTRAINT stores_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id, account_id]))
);
CREATE INDEX stores_suspended ON seller.stores (account_id) WHERE suspension_id IS NOT NULL;
ALTER TABLE seller.stores ADD CONSTRAINT stores_store_account_key UNIQUE (store_id, account_id);
ALTER TABLE seller.stores ADD CONSTRAINT stores_current_closure_key UNIQUE (store_id, current_closed_at);
CREATE UNIQUE INDEX stores_store_code ON seller.stores (store_code);
CREATE UNIQUE INDEX stores_current_account ON seller.stores (account_id) WHERE status <> 'CLOSED';
CREATE INDEX stores_account ON seller.stores (account_id);
CREATE INDEX stores_admin_list ON seller.stores (created_at DESC, store_id DESC);
CREATE INDEX stores_retire_pending ON seller.stores (store_id) WHERE status = 'CLOSED' AND retired_at IS NULL;
CREATE INDEX stores_purge_pending ON seller.stores (store_id) WHERE retired_at IS NOT NULL AND pii_purged_at IS NULL;

CREATE TABLE seller.store_closures (
    store_id             UUID NOT NULL REFERENCES seller.stores (store_id),
    closed_at            TIMESTAMPTZ NOT NULL,
    reopened_at          TIMESTAMPTZ,
    open_closed_at       TIMESTAMPTZ GENERATED ALWAYS AS (CASE WHEN reopened_at IS NULL THEN closed_at END) STORED,
    PRIMARY KEY (store_id, closed_at),
    CONSTRAINT store_closures_open_key UNIQUE (store_id, open_closed_at),
    CONSTRAINT store_closures_reopened_check CHECK (reopened_at IS NULL OR reopened_at >= closed_at),
    CONSTRAINT store_closures_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id]))
);
CREATE UNIQUE INDEX store_closures_current ON seller.store_closures (store_id) WHERE reopened_at IS NULL;

CREATE TABLE seller.store_closure_reasons (
    store_id     UUID NOT NULL,
    closed_at    TIMESTAMPTZ NOT NULL,
    kind         TEXT NOT NULL,
    source_id    UUID NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL,
    cancel_unshipped_orders BOOLEAN NOT NULL,
    released_at  TIMESTAMPTZ,
    PRIMARY KEY (store_id, closed_at, kind, source_id),
    CONSTRAINT store_closure_reasons_kind_check CHECK (kind IN ('ACCOUNT_OWNER', 'TERMINATION', 'ACCOUNT_DELETION')),
    CONSTRAINT store_closure_reasons_source_check CHECK ((kind = 'TERMINATION') = (source_id <> '00000000-0000-0000-0000-000000000000'::uuid)),
    CONSTRAINT store_closure_reasons_cancel_check CHECK (kind = 'TERMINATION' OR NOT cancel_unshipped_orders),
    CONSTRAINT store_closure_reasons_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id]))
);

CREATE TABLE seller.store_closing_reasons (
    store_id   UUID NOT NULL REFERENCES seller.stores (store_id),
    kind       TEXT NOT NULL,
    source_id  UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    cancel_unshipped_orders BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (store_id, kind, source_id),
    CONSTRAINT store_closing_reasons_kind_check CHECK (kind IN ('ACCOUNT_OWNER', 'TERMINATION', 'ACCOUNT_DELETION')),
    CONSTRAINT store_closing_reasons_source_check CHECK ((kind = 'TERMINATION') = (source_id <> '00000000-0000-0000-0000-000000000000'::uuid)),
    CONSTRAINT store_closing_reasons_cancel_check CHECK (kind = 'TERMINATION' OR NOT cancel_unshipped_orders),
    CONSTRAINT store_closing_reasons_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id]))
);

ALTER TABLE seller.store_closures
    ADD CONSTRAINT store_closures_current_fkey FOREIGN KEY (store_id, open_closed_at) REFERENCES seller.stores (store_id, current_closed_at) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE seller.store_closure_reasons
    ADD CONSTRAINT store_closure_reasons_closure_fkey FOREIGN KEY (store_id, closed_at) REFERENCES seller.store_closures (store_id, closed_at);
ALTER TABLE seller.stores
    ADD CONSTRAINT stores_current_closure_fkey FOREIGN KEY (store_id, current_closed_at) REFERENCES seller.store_closures (store_id, open_closed_at) DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE seller.restrictions (
    id                        UUID PRIMARY KEY,
    account_id                UUID NOT NULL,
    kind                      TEXT NOT NULL,
    source_kind               TEXT NOT NULL,
    source_id                 TEXT NOT NULL,
    affects_identity          BOOLEAN NOT NULL,
    starts_at                 TIMESTAMPTZ NOT NULL,
    ends_at                   TIMESTAMPTZ,
    lifted_at                 TIMESTAMPTZ,
    basis                     TEXT,
    termination_ground        TEXT,
    risk_ground               TEXT,
    CONSTRAINT restrictions_source_key UNIQUE (source_kind, source_id, kind),
    CONSTRAINT restrictions_kind_check CHECK (kind IN ('SUSPENDED', 'TERMINATED')),
    CONSTRAINT restrictions_source_kind_check CHECK (source_kind IN ('MEASURE')),
    CONSTRAINT restrictions_source_id_check CHECK (source_id <> ''),
    CONSTRAINT restrictions_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, account_id]))
);
CREATE INDEX restrictions_account ON seller.restrictions (account_id, starts_at, ends_at);
CREATE INDEX restrictions_active_timed ON seller.restrictions (ends_at, starts_at) WHERE lifted_at IS NULL AND ends_at IS NOT NULL;
CREATE INDEX restrictions_active_open ON seller.restrictions (starts_at) WHERE lifted_at IS NULL AND ends_at IS NULL;

CREATE TABLE seller.measure_identities (
    restriction_id UUID NOT NULL REFERENCES seller.restrictions (id),
    kind           TEXT NOT NULL,
    key_id         TEXT NOT NULL,
    hash           BYTEA NOT NULL,
    PRIMARY KEY (restriction_id, kind, hash),
    CONSTRAINT measure_identities_kind_check CHECK (kind IN ('TAX_ID', 'BANK_ACCOUNT')),
    CONSTRAINT measure_identities_key_check CHECK (key_id <> ''),
    CONSTRAINT measure_identities_hash_check CHECK (octet_length(hash) = 32),
    CONSTRAINT measure_identities_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[restriction_id]))
);
CREATE INDEX measure_identities_hash ON seller.measure_identities (hash);

CREATE TABLE seller.kyc_applications (
    application_id          UUID PRIMARY KEY,
    store_id                UUID NOT NULL REFERENCES seller.stores (store_id),
    status                  TEXT NOT NULL DEFAULT 'DRAFT',
    version                 BIGINT NOT NULL DEFAULT 1,
    seller_type             TEXT NOT NULL,
    product_type            TEXT,
    website_url             TEXT,
    company_name            TEXT,
    tax_id                  TEXT,
    company_register_date   DATE,
    company_region_code      TEXT,
    company_postal_code      TEXT,
    company_administrative_area TEXT,
    company_locality         TEXT,
    company_address_line1    TEXT,
    company_address_line2    TEXT,
    company_phone           TEXT,
    submitted_at            TIMESTAMPTZ,
    submission_seq          BIGINT NOT NULL DEFAULT 0,
    decided_at              TIMESTAMPTZ,
    created_at              TIMESTAMPTZ NOT NULL,
    updated_at              TIMESTAMPTZ NOT NULL,
    pii_purged_at           TIMESTAMPTZ,
    CONSTRAINT kyc_applications_status_check CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED', 'REJECTED', 'CANCELLED')),
    CONSTRAINT kyc_applications_seller_type_check CHECK (seller_type IN ('INDIVIDUAL', 'COMPANY')),
    CONSTRAINT kyc_applications_version_check CHECK (version >= 1),
    CONSTRAINT kyc_applications_submission_seq_check CHECK (submission_seq >= 0 AND (status IN ('DRAFT', 'CANCELLED') OR submission_seq >= 1)),
    CONSTRAINT kyc_applications_product_type_check CHECK (char_length(product_type) BETWEEN 1 AND 100),
    CONSTRAINT kyc_applications_website_check CHECK (website_url ~ '^https?://[^/?#]+' AND char_length(website_url) <= 500),
    CONSTRAINT kyc_applications_company_name_check CHECK (char_length(company_name) BETWEEN 1 AND 200),
    CONSTRAINT kyc_applications_tax_id_check CHECK (tax_id ~ '^[0-9]{8}$'),
    CONSTRAINT kyc_applications_company_register_date_check CHECK (company_register_date >= DATE '1900-01-01'),
    CONSTRAINT kyc_applications_company_address_group_check CHECK (
        (company_region_code IS NULL) = (company_postal_code IS NULL) AND (company_region_code IS NULL) = (company_administrative_area IS NULL) AND
        (company_region_code IS NULL) = (company_locality IS NULL) AND (company_region_code IS NOT NULL OR company_address_line1 IS NULL)
    ),
    CONSTRAINT kyc_applications_company_region_code_check CHECK (company_region_code = 'TW'),
    CONSTRAINT kyc_applications_company_tw_check CHECK (
        company_region_code <> 'TW' OR (company_administrative_area ~ '^[0-9]{5}$' AND company_locality ~ '^[0-9]{8}$' AND
                                left(company_locality, 5) = company_administrative_area AND company_postal_code ~ '^[0-9]{3}$')
    ),
    CONSTRAINT kyc_applications_company_address_line1_check CHECK (char_length(company_address_line1) BETWEEN 1 AND 255),
    CONSTRAINT kyc_applications_company_address_line2_check CHECK (company_address_line2 IS NULL OR (char_length(company_address_line2) >= 1 AND char_length(company_address_line2) <= 255 AND company_address_line1 IS NOT NULL)),
    CONSTRAINT kyc_applications_company_phone_check CHECK (company_phone ~ '^0[0-9]{8,9}$'),
    CONSTRAINT kyc_applications_type_fields_check CHECK (
        seller_type = 'COMPANY' OR
        (company_name IS NULL AND tax_id IS NULL AND company_register_date IS NULL AND company_region_code IS NULL AND
         company_postal_code IS NULL AND company_administrative_area IS NULL AND company_locality IS NULL AND
         company_address_line1 IS NULL AND company_address_line2 IS NULL AND company_phone IS NULL)
    ),
    CONSTRAINT kyc_applications_complete_check CHECK (
        status NOT IN ('SUBMITTED', 'APPROVED', 'REJECTED') OR (
            submitted_at IS NOT NULL AND (pii_purged_at IS NOT NULL OR (
                (seller_type = 'INDIVIDUAL' OR
                 (seller_type = 'COMPANY' AND company_name IS NOT NULL AND tax_id IS NOT NULL))
            ))
        )
    ),
    CONSTRAINT kyc_applications_purged_check CHECK (
        pii_purged_at IS NULL OR (
            website_url IS NULL AND company_name IS NULL AND tax_id IS NULL AND
            company_register_date IS NULL AND company_region_code IS NULL AND company_postal_code IS NULL AND
            company_administrative_area IS NULL AND company_locality IS NULL AND company_address_line1 IS NULL AND
            company_address_line2 IS NULL AND company_phone IS NULL
        )
    ),
    CONSTRAINT kyc_applications_decided_check CHECK ((status IN ('APPROVED', 'REJECTED')) = (decided_at IS NOT NULL)),
    CONSTRAINT kyc_applications_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[application_id, store_id]))
);
CREATE UNIQUE INDEX kyc_applications_open ON seller.kyc_applications (store_id) WHERE status <> 'CANCELLED';
CREATE INDEX kyc_applications_store ON seller.kyc_applications (store_id, created_at DESC, application_id DESC);
CREATE INDEX kyc_applications_status_submitted ON seller.kyc_applications (status, submitted_at, application_id)
    WHERE status <> 'DRAFT' AND submitted_at IS NOT NULL;
CREATE INDEX kyc_applications_submitted ON seller.kyc_applications (submitted_at, application_id)
    WHERE status <> 'DRAFT' AND submitted_at IS NOT NULL;

CREATE TABLE seller.account_identity_hashes (
    source_store_id UUID NOT NULL REFERENCES seller.stores (store_id),
    field           TEXT NOT NULL,
    key_id          TEXT NOT NULL,
    hash            BYTEA NOT NULL,
    account_id      UUID NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (source_store_id, field, key_id, hash),
    CONSTRAINT account_identity_hashes_field_check CHECK (field IN ('TAX_ID', 'BANK_FINGERPRINT')),
    CONSTRAINT account_identity_hashes_key_check CHECK (key_id <> ''),
    CONSTRAINT account_identity_hashes_hash_check CHECK (octet_length(hash) = 32),
    CONSTRAINT account_identity_hashes_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[source_store_id, account_id]))
);
CREATE INDEX account_identity_hashes_account ON seller.account_identity_hashes (account_id);
CREATE INDEX account_identity_hashes_hash ON seller.account_identity_hashes (hash, key_id);

CREATE TABLE seller.kyc_documents (
    application_id UUID NOT NULL REFERENCES seller.kyc_applications (application_id),
    position       INTEGER NOT NULL DEFAULT 0,
    asset_id       UUID NOT NULL,
    object_key     TEXT NOT NULL,
    PRIMARY KEY (application_id, position),
    CONSTRAINT kyc_documents_position_check CHECK (position >= 0 AND position < 10),
    CONSTRAINT kyc_documents_asset_check CHECK (object_key <> ''),
    CONSTRAINT kyc_documents_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[application_id, asset_id]))
);

CREATE TABLE seller.kyc_registration_checks (
    check_id               UUID PRIMARY KEY,
    application_id         UUID NOT NULL REFERENCES seller.kyc_applications (application_id),
    seq                    BIGINT NOT NULL,
    request_kind           TEXT NOT NULL,
    requested_by_admin_id  UUID,
    requested_at           TIMESTAMPTZ NOT NULL,
    deadline_at            TIMESTAMPTZ NOT NULL,
    submission_seq         BIGINT NOT NULL,
    outcome                TEXT NOT NULL DEFAULT 'PENDING',
    queried_at             TIMESTAMPTZ,
    tax_id                 TEXT,
    name                   TEXT,
    address_text           TEXT,
    region_code             TEXT,
    postal_code             TEXT,
    administrative_area     TEXT,
    locality                TEXT,
    address_line1           TEXT,
    address_line2           TEXT,
    setup_date             DATE,
    organization_type      TEXT,
    status                 TEXT,
    status_text            TEXT,
    suspended_from         DATE,
    suspended_until        DATE,
    mismatched_fields      TEXT[] NOT NULL DEFAULT '{}',
    unverifiable_fields    TEXT[] NOT NULL DEFAULT '{}',
    CONSTRAINT kyc_registration_checks_seq_key UNIQUE (application_id, seq),
    CONSTRAINT kyc_registration_checks_seq_check CHECK (seq >= 1),
    CONSTRAINT kyc_registration_checks_deadline_check CHECK (deadline_at > requested_at),
    CONSTRAINT kyc_registration_checks_submission_seq_check CHECK (submission_seq >= 1),
    CONSTRAINT kyc_registration_checks_kind_check CHECK (
        (request_kind = 'SUBMIT' AND requested_by_admin_id IS NULL) OR
        (request_kind = 'ADMIN_REQUERY' AND requested_by_admin_id IS NOT NULL)
    ),
    CONSTRAINT kyc_registration_checks_outcome_check CHECK (outcome IN ('PENDING', 'FOUND', 'NOT_FOUND', 'UNAVAILABLE', 'CANCELLED')),
    CONSTRAINT kyc_registration_checks_queried_check CHECK ((outcome = 'PENDING') = (queried_at IS NULL)),
    CONSTRAINT kyc_registration_checks_found_check CHECK (
        (outcome = 'FOUND' AND tax_id IS NOT NULL AND tax_id ~ '^[0-9]{8}$' AND name IS NOT NULL AND char_length(name) >= 1
            AND address_text IS NOT NULL AND status IS NOT NULL AND status IN ('ACTIVE', 'ORDERED_TO_DISSOLVE', 'TERMINATED', 'UNKNOWN') AND status_text IS NOT NULL) OR
        (outcome <> 'FOUND' AND tax_id IS NULL AND name IS NULL AND address_text IS NULL AND region_code IS NULL
            AND postal_code IS NULL AND administrative_area IS NULL AND locality IS NULL AND address_line1 IS NULL
            AND address_line2 IS NULL AND setup_date IS NULL AND organization_type IS NULL AND status IS NULL
            AND status_text IS NULL AND suspended_from IS NULL AND suspended_until IS NULL
            AND mismatched_fields = '{}' AND unverifiable_fields = '{}')
    ),
    CONSTRAINT kyc_registration_checks_address_group_check CHECK (
        (region_code IS NULL) = (postal_code IS NULL) AND (region_code IS NULL) = (administrative_area IS NULL) AND
        (region_code IS NULL) = (locality IS NULL) AND (region_code IS NOT NULL OR address_line1 IS NULL)
    ),
    CONSTRAINT kyc_registration_checks_region_code_check CHECK (region_code = 'TW'),
    CONSTRAINT kyc_registration_checks_tw_check CHECK (
        region_code <> 'TW' OR (administrative_area ~ '^[0-9]{5}$' AND locality ~ '^[0-9]{8}$' AND
                                left(locality, 5) = administrative_area AND postal_code ~ '^[0-9]{3}$')
    ),
    CONSTRAINT kyc_registration_checks_address_line1_check CHECK (char_length(address_line1) BETWEEN 1 AND 255),
    CONSTRAINT kyc_registration_checks_address_line2_check CHECK (address_line2 IS NULL OR (char_length(address_line2) >= 1 AND char_length(address_line2) <= 255 AND address_line1 IS NOT NULL)),
    CONSTRAINT kyc_registration_checks_suspension_check CHECK (suspended_from IS NULL OR suspended_until IS NULL OR suspended_until >= suspended_from),
    CONSTRAINT kyc_registration_checks_fields_check CHECK (
        mismatched_fields <@ ARRAY['business.company_name', 'business.company_address', 'business.company_register_date']::text[] AND
        unverifiable_fields <@ ARRAY['business.company_name', 'business.company_address', 'business.company_register_date']::text[] AND
        NOT (mismatched_fields && unverifiable_fields)
    ),
    CONSTRAINT kyc_registration_checks_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[check_id, application_id]))
);
CREATE INDEX kyc_registration_checks_pending ON seller.kyc_registration_checks (deadline_at) WHERE outcome = 'PENDING';

CREATE TABLE seller.kyc_reviews (
    review_id          UUID PRIMARY KEY,
    application_id     UUID NOT NULL REFERENCES seller.kyc_applications (application_id),
    action             TEXT NOT NULL,
    reviewer_admin_id  UUID,
    reason             TEXT,
    internal_note      TEXT,
    decided_at         TIMESTAMPTZ NOT NULL,
    registration_check_id UUID REFERENCES seller.kyc_registration_checks (check_id) ON DELETE SET NULL,
    CONSTRAINT kyc_reviews_action_check CHECK (action IN ('SUBMIT', 'APPROVE', 'REJECT', 'CANCEL')),
    CONSTRAINT kyc_reviews_reviewer_check CHECK (
        (action IN ('APPROVE', 'REJECT') AND reviewer_admin_id IS NOT NULL) OR
        (action IN ('SUBMIT', 'CANCEL') AND reviewer_admin_id IS NULL)
    ),
    CONSTRAINT kyc_reviews_reason_check CHECK (char_length(reason) BETWEEN 1 AND 1000),
    CONSTRAINT kyc_reviews_reject_reason_check CHECK (action <> 'REJECT' OR reason IS NOT NULL),
    CONSTRAINT kyc_reviews_internal_note_check CHECK (internal_note IS NULL OR (action = 'REJECT' AND char_length(internal_note) BETWEEN 1 AND 1000)),
    CONSTRAINT kyc_reviews_registration_check_check CHECK (registration_check_id IS NULL OR action IN ('APPROVE', 'REJECT')),
    CONSTRAINT kyc_reviews_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[review_id, application_id]))
);
CREATE INDEX kyc_reviews_application ON seller.kyc_reviews (application_id, decided_at, review_id);
CREATE INDEX kyc_reviews_registration_check ON seller.kyc_reviews (registration_check_id) WHERE registration_check_id IS NOT NULL;

CREATE TABLE seller.kyc_review_issues (
    issue_id           UUID PRIMARY KEY,
    review_id          UUID NOT NULL REFERENCES seller.kyc_reviews (review_id),
    position           INTEGER NOT NULL,
    field              TEXT NOT NULL,
    document_asset_id  UUID,
    code               TEXT NOT NULL,
    message            TEXT NOT NULL,
    resolved_at        TIMESTAMPTZ,
    CONSTRAINT kyc_review_issues_position_key UNIQUE (review_id, position),
    CONSTRAINT kyc_review_issues_position_check CHECK (position >= 0),
    CONSTRAINT kyc_review_issues_field_check CHECK (field IN (
        'product_type',
        'website_url',
        'business.company_name',
        'business.tax_id',
        'business.company_register_date',
        'business.company_address',
        'business.company_phone',
        'business.company_documents'
    )),
    CONSTRAINT kyc_review_issues_code_check CHECK (code IN ('UNREADABLE', 'MISMATCH', 'EXPIRED', 'MISSING', 'INVALID', 'OTHER')),
    CONSTRAINT kyc_review_issues_message_check CHECK (char_length(message) BETWEEN 1 AND 500),
    CONSTRAINT kyc_review_issues_asset_check CHECK (
        document_asset_id IS NULL OR
        field = 'business.company_documents'
    ),
    CONSTRAINT kyc_review_issues_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[issue_id, review_id]))
);

CREATE TABLE seller.kyc_document_accesses (
    access_id      UUID PRIMARY KEY,
    application_id UUID NOT NULL REFERENCES seller.kyc_applications (application_id),
    position       INTEGER NOT NULL,
    asset_id       UUID NOT NULL,
    admin_id       UUID   NOT NULL,
    accessed_at    TIMESTAMPTZ NOT NULL,
        CONSTRAINT kyc_document_accesses_position_check CHECK (position >= 0 AND position < 10),
    CONSTRAINT kyc_document_accesses_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[access_id, application_id, asset_id, admin_id]))
);
CREATE INDEX kyc_document_accesses_application ON seller.kyc_document_accesses (application_id, accessed_at DESC, access_id DESC);

CREATE TABLE seller.agreement_acceptances (
    acceptance_id        UUID        PRIMARY KEY,
    store_id             UUID      NOT NULL REFERENCES seller.stores (store_id),
    kind                 TEXT        NOT NULL,
    version              TEXT        NOT NULL,
    account_id           UUID      NOT NULL,
    accepted_at          TIMESTAMPTZ NOT NULL,
    submission_review_id UUID        REFERENCES seller.kyc_reviews (review_id),
    client_ip            INET,
    user_agent           TEXT,
    pii_purged_at        TIMESTAMPTZ,
    CONSTRAINT agreement_acceptances_kind_check CHECK (kind IN ('SELLER_TERMS', 'KYC_PRIVACY_NOTICE')),
    CONSTRAINT agreement_acceptances_version_check CHECK (char_length(version) >= 1),
    CONSTRAINT agreement_acceptances_user_agent_check CHECK (user_agent IS NULL OR char_length(user_agent) BETWEEN 1 AND 512),
    CONSTRAINT agreement_acceptances_source_check CHECK (
        (kind = 'SELLER_TERMS' AND submission_review_id IS NULL) OR
        (kind = 'KYC_PRIVACY_NOTICE' AND submission_review_id IS NOT NULL)
    ),
    CONSTRAINT agreement_acceptances_purged_check CHECK (pii_purged_at IS NULL OR (client_ip IS NULL AND user_agent IS NULL)),
    CONSTRAINT agreement_acceptances_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[acceptance_id, store_id, account_id]))
);
CREATE UNIQUE INDEX agreement_acceptances_seller_terms ON seller.agreement_acceptances (store_id) WHERE kind = 'SELLER_TERMS';
CREATE INDEX agreement_acceptances_submission ON seller.agreement_acceptances (submission_review_id) WHERE submission_review_id IS NOT NULL;
CREATE INDEX agreement_acceptances_store ON seller.agreement_acceptances (store_id, accepted_at, acceptance_id);

CREATE TABLE seller.store_blocks (
    store_id   UUID NOT NULL REFERENCES seller.stores (store_id),
    buyer_id   UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (store_id, buyer_id),
    CONSTRAINT store_blocks_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id, buyer_id]))
);
CREATE INDEX store_blocks_buyer ON seller.store_blocks (buyer_id, store_id);

CREATE TABLE seller.payout_capabilities (
    store_id         UUID      PRIMARY KEY REFERENCES seller.stores (store_id),
    provider         TEXT        NOT NULL,
    transfers_active BOOLEAN     NOT NULL,
    updated_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT payout_capabilities_provider_check CHECK (provider ~ '^[a-z][a-z0-9_]{0,39}$'),
    CONSTRAINT payout_capabilities_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id]))
);

CREATE TABLE seller.evidence_snapshots (
    id              UUID        PRIMARY KEY,
    capture_id      UUID        NOT NULL,
    content_kind    TEXT        NOT NULL,
    content_id      UUID      NOT NULL,
    store_id        UUID      NOT NULL,
    captured_at     TIMESTAMPTZ NOT NULL,
    content         JSONB       NOT NULL,
    content_sha256  BYTEA       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    CONSTRAINT evidence_snapshots_kind_check CHECK (content_kind = 'STORE'),
    CONSTRAINT evidence_snapshots_store_check CHECK (content_id = store_id),
    CONSTRAINT evidence_snapshots_content_check CHECK (jsonb_typeof(content) = 'object'),
    CONSTRAINT evidence_snapshots_content_sha256_check CHECK (octet_length(content_sha256) = 32),
    UNIQUE (capture_id, content_kind, content_id, content_sha256),
    CONSTRAINT evidence_snapshots_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, capture_id, content_id, store_id]))
);
CREATE VIEW seller.store_requirement_flags AS
SELECT s.store_id,
       s.account_id,
       s.status <> 'CLOSED' AS active,
       s.status <> 'CLOSING' AS not_closing,
       (c.kyc_approved AND c.transfers_active) AS onboarding_complete,
       (s.store_name IS NOT NULL)::boolean AS has_store_name,
       (s.logo_key IS NOT NULL)::boolean AS has_logo,
       (s.locality IS NOT NULL)::boolean AS has_address,
       c.kyc_approved,
       c.transfers_active
FROM seller.stores s
CROSS JOIN LATERAL (
    SELECT EXISTS (
               SELECT 1 FROM seller.kyc_applications a WHERE a.store_id = s.store_id AND a.status = 'APPROVED'
           ) AS kyc_approved,
           EXISTS (
               SELECT 1 FROM seller.payout_capabilities p WHERE p.store_id = s.store_id AND p.transfers_active
           ) AS transfers_active
) c;

CREATE TYPE seller.effective_restriction AS (id UUID, account_id UUID, source_kind TEXT, source_id TEXT, affects_identity BOOLEAN);

CREATE FUNCTION seller.effective_restrictions(at TIMESTAMPTZ) RETURNS SETOF seller.effective_restriction
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT r.id, r.account_id, r.source_kind, r.source_id, r.affects_identity
    FROM seller.restrictions r
    WHERE r.lifted_at IS NULL AND r.starts_at <= at AND (r.ends_at IS NULL OR r.ends_at > at);
END;

CREATE TYPE seller.measure_identity_source AS (measure_id UUID, account_id UUID, kind TEXT, key_id TEXT, hash BYTEA, created_at TIMESTAMPTZ);

CREATE FUNCTION seller.measure_identity_sources(at TIMESTAMPTZ) RETURNS SETOF seller.measure_identity_source
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT e.source_id::uuid, e.account_id, mi.kind, mi.key_id, mi.hash, NULL::timestamptz
    FROM seller.measure_identities mi
    JOIN seller.effective_restrictions(at) e ON e.id = mi.restriction_id
    WHERE e.affects_identity
    UNION ALL
    SELECT e.source_id::uuid, e.account_id, CASE o.field WHEN 'TAX_ID' THEN 'TAX_ID' ELSE 'BANK_ACCOUNT' END, o.key_id, o.hash, o.created_at
    FROM seller.account_identity_hashes o
    JOIN seller.effective_restrictions(at) e ON e.account_id = o.account_id
    WHERE e.affects_identity;
END;

CREATE TYPE seller.measure_identity_hit AS (measure_id UUID, account_id UUID, field TEXT, created_at TIMESTAMPTZ);

CREATE FUNCTION seller.identity_hash_hits(sources seller.measure_identity_source[]) RETURNS SETOF seller.measure_identity_hit
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT s.measure_id, f.account_id, f.field, GREATEST(f.created_at, s.created_at)
    FROM unnest(sources) s
    JOIN seller.account_identity_hashes f ON f.hash = s.hash AND f.key_id = s.key_id
    WHERE s.kind = CASE f.field WHEN 'TAX_ID' THEN 'TAX_ID' ELSE 'BANK_ACCOUNT' END;
END;

CREATE FUNCTION seller.measure_identity_hits(at TIMESTAMPTZ) RETURNS SETOF seller.measure_identity_hit
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT s.measure_id, f.account_id, f.field, GREATEST(f.created_at, s.created_at)
    FROM seller.measure_identity_sources(at) s
    JOIN seller.account_identity_hashes f ON f.hash = s.hash AND f.key_id = s.key_id
    WHERE s.kind = CASE f.field WHEN 'TAX_ID' THEN 'TAX_ID' ELSE 'BANK_ACCOUNT' END;
END;

CREATE TYPE seller.pub_store_standing AS (store_id UUID, account_id UUID, store_name TEXT, closed BOOLEAN, pii_purged_at TIMESTAMPTZ, created_at TIMESTAMPTZ);

CREATE FUNCTION seller.pub_store_standings() RETURNS SETOF seller.pub_store_standing
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT s.store_id, s.account_id, s.store_name, s.status = 'CLOSED', s.pii_purged_at, s.created_at
    FROM seller.stores s;
END;

CREATE TYPE seller.pub_bank_account_hit AS (source_id UUID, account_id UUID, first_hit_at TIMESTAMPTZ, store_id UUID, restricted BOOLEAN);

CREATE FUNCTION seller.pub_bank_account_hits(at TIMESTAMPTZ) RETURNS SETOF seller.pub_bank_account_hit
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT h.measure_id, h.account_id, min(h.created_at), st.store_id,
           EXISTS (SELECT 1 FROM seller.effective_restrictions(at) e WHERE e.account_id = h.account_id)
    FROM seller.measure_identity_hits(at) h
    CROSS JOIN LATERAL (
        SELECT s.store_id
        FROM seller.stores s
        WHERE s.account_id = h.account_id
        ORDER BY s.created_at DESC, s.store_id DESC
        LIMIT 1
    ) st
    WHERE h.field = 'BANK_FINGERPRINT'
    GROUP BY h.measure_id, h.account_id, st.store_id;
END;

CREATE TYPE seller.pub_exposable_store AS (store_id UUID);

CREATE FUNCTION seller.pub_exposable_stores(at TIMESTAMPTZ) RETURNS SETOF seller.pub_exposable_store
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT f.store_id
    FROM seller.store_requirement_flags f
    WHERE f.active AND f.not_closing AND f.onboarding_complete AND f.has_store_name AND f.has_logo AND f.has_address
      AND NOT EXISTS (SELECT 1 FROM seller.effective_restrictions(at) e WHERE e.account_id = f.account_id);
END;

CREATE TYPE seller.review_item AS (
    kind TEXT,
    item_id TEXT,
    report_id UUID,
    case_id UUID,
    inquiry_id UUID,
    authority_order_id UUID,
    target_position SMALLINT,
    account_id UUID,
    measure_id UUID,
    request_id UUID,
    kyc_application_id UUID,
    match_review_id UUID,
    store_id UUID,
    store_name TEXT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ
);

CREATE FUNCTION seller.account_sanction_lifted_at(lifted_account_id UUID, at TIMESTAMPTZ) RETURNS TIMESTAMPTZ
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT max(least(r.ends_at, r.lifted_at))
    FROM seller.restrictions r
    WHERE r.account_id = lifted_account_id
      AND least(r.ends_at, r.lifted_at) <= at
      AND least(r.ends_at, r.lifted_at) > r.starts_at;
END;

CREATE FUNCTION seller.review_kyc_application(at TIMESTAMPTZ) RETURNS SETOF seller.review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'KYC_APPLICATION'::text, k.application_id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::uuid,
           NULL::uuid, NULL::uuid, k.application_id, NULL::uuid, k.store_id, COALESCE(s.store_name, ''),
           greatest(k.submitted_at, (SELECT max(c.reopened_at) FROM seller.store_closures c WHERE c.store_id = k.store_id), seller.account_sanction_lifted_at(s.account_id, at)),
           greatest(k.submitted_at, (SELECT max(c.reopened_at) FROM seller.store_closures c WHERE c.store_id = k.store_id), seller.account_sanction_lifted_at(s.account_id, at)) + INTERVAL '168 hours'
    FROM seller.kyc_applications k
    JOIN seller.stores s ON s.store_id = k.store_id
    WHERE k.status = 'SUBMITTED' AND s.status = 'ACTIVE'
      AND NOT EXISTS (SELECT 1 FROM seller.effective_restrictions(at) e WHERE e.account_id = s.account_id);
END;

CREATE TYPE seller.pub_review_item AS (
    kind TEXT,
    item_id TEXT,
    report_id UUID,
    case_id UUID,
    inquiry_id UUID,
    authority_order_id UUID,
    target_position SMALLINT,
    account_id UUID,
    measure_id UUID,
    request_id UUID,
    kyc_application_id UUID,
    match_review_id UUID,
    store_id UUID,
    store_name TEXT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ
);

CREATE FUNCTION seller.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF seller.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT * FROM seller.review_kyc_application(at);
END;

CREATE TYPE seller.pub_retired_store AS (store_id UUID);

CREATE FUNCTION seller.pub_retired_stores() RETURNS SETOF seller.pub_retired_store
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT s.store_id
    FROM seller.stores s
    WHERE s.retired_at IS NOT NULL;
END;

CREATE FUNCTION seller.stores_account_immutable() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.account_id IS DISTINCT FROM OLD.account_id THEN
        RAISE EXCEPTION 'seller.stores 的擁有者帳號不能改（店家 %）', OLD.store_id USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER stores_account_immutable BEFORE UPDATE OF account_id ON seller.stores
    FOR EACH ROW EXECUTE FUNCTION seller.stores_account_immutable();
