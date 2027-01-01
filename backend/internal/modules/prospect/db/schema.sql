CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA prospect;

CREATE TABLE prospect.prospects (
    prospect_id             UUID PRIMARY KEY,
    version                 BIGINT NOT NULL DEFAULT 1,
    display_name            TEXT NOT NULL,
    vendor_type             TEXT NOT NULL,
    status                  TEXT NOT NULL DEFAULT 'ACTIVE',
    outreach_status         TEXT NOT NULL DEFAULT 'NOT_CONTACTED',
    live                    BOOLEAN GENERATED ALWAYS AS (status <> 'ARCHIVED') STORED,
    tax_id                  TEXT,
    converted_store_id      UUID,
    converted_at            TIMESTAMPTZ,
    merged_into             UUID REFERENCES prospect.prospects (prospect_id),
    category                TEXT,
    region                  TEXT,
    product_summary         TEXT,
    positioning             TEXT,
    research_summary        TEXT,
    priority_letter         TEXT,
    priority_stars          INTEGER NOT NULL DEFAULT 0,
    logo_key                TEXT,
    logo_asset_id           UUID,
    logo_source_url         TEXT,
    cover_key               TEXT,
    cover_asset_id          UUID,
    cover_source_url        TEXT,
    created_by_admin_id     UUID,
    updated_by_admin_id     UUID,
    created_at              TIMESTAMPTZ NOT NULL,
    updated_at              TIMESTAMPTZ NOT NULL,
    CONSTRAINT prospects_version_check CHECK (version >= 1),
    CONSTRAINT prospects_display_name_check CHECK (char_length(display_name) >= 1 AND char_length(display_name) <= 255 AND display_name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT prospects_vendor_type_check CHECK (vendor_type IN ('INDIVIDUAL', 'BUSINESS')),
    CONSTRAINT prospects_status_check CHECK (status IN ('ACTIVE', 'ARCHIVED', 'CONVERTED')),
    CONSTRAINT prospects_outreach_check CHECK (outreach_status IN ('NOT_CONTACTED', 'INVITED', 'REPLIED', 'DECLINED', 'DO_NOT_CONTACT', 'CONVERTED')),
    CONSTRAINT prospects_tax_id_check CHECK (tax_id ~ '^[0-9]{8}$'),
    CONSTRAINT prospects_converted_check CHECK (
        (status = 'CONVERTED') = (converted_store_id IS NOT NULL) AND (converted_store_id IS NULL) = (converted_at IS NULL) AND
        (status = 'CONVERTED') = (outreach_status = 'CONVERTED')
    ),
    CONSTRAINT prospects_merged_check CHECK (merged_into IS NULL OR (status = 'ARCHIVED' AND merged_into <> prospect_id)),
    CONSTRAINT prospects_priority_check CHECK (priority_stars >= 0 AND char_length(priority_letter) >= 1 AND char_length(priority_letter) <= 4),
    CONSTRAINT prospects_text_check CHECK (
        char_length(category) >= 1 AND char_length(category) <= 100 AND
        char_length(region) >= 1 AND char_length(region) <= 100 AND
        char_length(product_summary) >= 1 AND char_length(positioning) >= 1 AND char_length(research_summary) >= 1
    ),
    CONSTRAINT prospects_images_check CHECK (
        ((logo_key IS NULL) = (logo_asset_id IS NULL)) AND ((cover_key IS NULL) = (cover_asset_id IS NULL)) AND
        (status <> 'ARCHIVED' OR (logo_key IS NULL AND cover_key IS NULL))
    ),
    CONSTRAINT prospects_source_urls_check CHECK ((logo_key IS NOT NULL OR logo_source_url IS NULL) AND (cover_key IS NOT NULL OR cover_source_url IS NULL)),
    CONSTRAINT prospects_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[prospect_id]))
);
CREATE UNIQUE INDEX prospects_tax_id ON prospect.prospects (tax_id) WHERE tax_id IS NOT NULL AND live;
CREATE UNIQUE INDEX prospects_converted_store ON prospect.prospects (converted_store_id) WHERE converted_store_id IS NOT NULL;
CREATE INDEX prospects_list ON prospect.prospects (updated_at DESC, prospect_id DESC);
CREATE INDEX prospects_active_name ON prospect.prospects (lower(display_name), created_at, prospect_id) WHERE status = 'ACTIVE';
CREATE INDEX prospects_tax_id_scan ON prospect.prospects (created_at, prospect_id) WHERE status = 'ACTIVE' AND tax_id IS NOT NULL;
CREATE INDEX prospects_merged_into ON prospect.prospects (merged_into) WHERE merged_into IS NOT NULL;

CREATE TABLE prospect.prospect_contacts (
    prospect_id    UUID NOT NULL REFERENCES prospect.prospects (prospect_id),
    kind           TEXT NOT NULL,
    value          TEXT NOT NULL,
    match_key      TEXT,
    is_primary     BOOLEAN NOT NULL,
    primary_marker BOOLEAN GENERATED ALWAYS AS (CASE WHEN is_primary THEN true END) STORED,
    has_contact    BOOLEAN GENERATED ALWAYS AS (true) STORED,
    PRIMARY KEY (prospect_id, kind, value),
    CONSTRAINT prospect_contacts_primary UNIQUE (prospect_id, kind, primary_marker),
    CONSTRAINT prospect_contacts_has_primary FOREIGN KEY (prospect_id, kind, has_contact)
        REFERENCES prospect.prospect_contacts (prospect_id, kind, primary_marker) DEFERRABLE INITIALLY DEFERRED,
    CONSTRAINT prospect_contacts_kind_check CHECK (kind IN ('EMAIL', 'PHONE', 'WEBSITE', 'SOCIAL')),
    CONSTRAINT prospect_contacts_value_check CHECK (
        char_length(value) >= 1 AND value !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$' AND
        char_length(value) <= CASE kind WHEN 'EMAIL' THEN 255 WHEN 'PHONE' THEN 50 ELSE 500 END
    ),
    CONSTRAINT prospect_contacts_match_key_check CHECK (
        match_key IS NULL OR (char_length(match_key) <= 600 AND CASE kind
            WHEN 'EMAIL' THEN match_key ~ '^EMAIL:.+$'
            WHEN 'PHONE' THEN match_key ~ '^PHONE:.+$'
            WHEN 'WEBSITE' THEN match_key ~ '^(DOMAIN|SOCIAL):.+$'
            ELSE match_key ~ '^SOCIAL:.+$'
        END)
    ),
    CONSTRAINT prospect_contacts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[prospect_id]))
);
CREATE INDEX prospect_contacts_match_key ON prospect.prospect_contacts (match_key, prospect_id) WHERE match_key IS NOT NULL;

CREATE TABLE prospect.prospect_distinct_pairs (
    low_prospect_id       UUID NOT NULL REFERENCES prospect.prospects (prospect_id),
    high_prospect_id      UUID NOT NULL REFERENCES prospect.prospects (prospect_id),
    confirmed_by_admin_id UUID   NOT NULL,
    confirmed_at          TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (low_prospect_id, high_prospect_id),
    CONSTRAINT prospect_distinct_pairs_order_check CHECK (low_prospect_id < high_prospect_id),
    CONSTRAINT prospect_distinct_pairs_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[low_prospect_id, high_prospect_id, confirmed_by_admin_id]))
);
CREATE INDEX prospect_distinct_pairs_high ON prospect.prospect_distinct_pairs (high_prospect_id);

CREATE TABLE prospect.prospect_categories (
    prospect_id UUID NOT NULL REFERENCES prospect.prospects (prospect_id),
    category_id TEXT NOT NULL,
    PRIMARY KEY (prospect_id, category_id),
    CONSTRAINT prospect_categories_category_check CHECK (char_length(category_id) BETWEEN 1 AND 64),
    CONSTRAINT prospect_categories_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[prospect_id]))
);
