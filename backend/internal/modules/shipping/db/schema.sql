CREATE SCHEMA shipping;

CREATE TABLE shipping.shipping_profiles (
    profile_id UUID        PRIMARY KEY,
    store_id   UUID      NOT NULL,
    position   INTEGER     NOT NULL,
    name       TEXT        NOT NULL,
    is_default BOOLEAN     NOT NULL,
    handling_days INTEGER  NOT NULL,
    version    BIGINT      NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT shipping_profiles_name_check CHECK (char_length(name) BETWEEN 1 AND 50),
    CONSTRAINT shipping_profiles_handling_days_check CHECK (handling_days BETWEEN 1 AND 7),
    CONSTRAINT shipping_profiles_version_check CHECK (version >= 1),
    CONSTRAINT shipping_profiles_store_name_key UNIQUE (store_id, name),
    CONSTRAINT shipping_profiles_position_key UNIQUE (store_id, position),
    CONSTRAINT shipping_profiles_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[profile_id, store_id]))
);

CREATE UNIQUE INDEX shipping_profiles_default_idx ON shipping.shipping_profiles (store_id) WHERE is_default;

CREATE TABLE shipping.shipping_zones (
    zone_id          UUID    PRIMARY KEY,
    profile_id       UUID    NOT NULL REFERENCES shipping.shipping_profiles (profile_id) ON DELETE CASCADE,
    position         INTEGER NOT NULL,
    name             TEXT    NOT NULL,
    is_rest_of_world BOOLEAN NOT NULL,
    CONSTRAINT shipping_zones_position_key UNIQUE (profile_id, position),
    CONSTRAINT shipping_zones_name_check CHECK (char_length(name) BETWEEN 1 AND 50),
    CONSTRAINT shipping_zones_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[zone_id, profile_id]))
);

CREATE UNIQUE INDEX shipping_zones_rest_of_world_idx ON shipping.shipping_zones (profile_id) WHERE is_rest_of_world;

CREATE TABLE shipping.shipping_zone_members (
    zone_id             UUID   NOT NULL REFERENCES shipping.shipping_zones (zone_id) ON DELETE CASCADE,
    region_code         TEXT   NOT NULL,
    administrative_area TEXT   NOT NULL DEFAULT '',
    locality            TEXT   NOT NULL DEFAULT '',
    PRIMARY KEY (zone_id, region_code, administrative_area, locality),
    CONSTRAINT shipping_zone_members_region_check CHECK (region_code ~ '^[A-Z]{2}$'),
    CONSTRAINT shipping_zone_members_locality_check CHECK (locality = '' OR administrative_area <> ''),
    CONSTRAINT shipping_zone_members_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[zone_id]))
);

CREATE TABLE shipping.store_shipping_options (
    option_id  UUID        PRIMARY KEY,
    store_id   UUID      NOT NULL,
    position   INTEGER     NOT NULL,
    name       TEXT        NOT NULL,
    version    BIGINT      NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT store_shipping_options_name_check CHECK (char_length(name) BETWEEN 1 AND 50),
    CONSTRAINT store_shipping_options_version_check CHECK (version >= 1),
    CONSTRAINT store_shipping_options_store_name_key UNIQUE (store_id, name),
    CONSTRAINT store_shipping_options_position_key UNIQUE (store_id, position),
    CONSTRAINT store_shipping_options_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[option_id, store_id]))
);

CREATE TABLE shipping.shipping_rates (
    zone_id                 UUID    NOT NULL REFERENCES shipping.shipping_zones (zone_id) ON DELETE CASCADE,
    option_id               UUID    NOT NULL REFERENCES shipping.store_shipping_options (option_id) ON DELETE CASCADE,
    kind                    TEXT    NOT NULL,
    amount                  BIGINT  NOT NULL,
    additional_item_amount  BIGINT  NOT NULL DEFAULT 0,
    free_shipping_threshold BIGINT,
    currency                TEXT    NOT NULL,
    transit_days_min        INTEGER NOT NULL,
    transit_days_max        INTEGER NOT NULL,
    PRIMARY KEY (zone_id, option_id),
    CONSTRAINT shipping_rates_kind_check CHECK (kind IN ('FLAT', 'PER_ITEM')),
    CONSTRAINT shipping_rates_amount_check CHECK (amount >= 0 AND additional_item_amount >= 0),
    CONSTRAINT shipping_rates_flat_additional_check CHECK (kind = 'PER_ITEM' OR additional_item_amount = 0),
    CONSTRAINT shipping_rates_threshold_check CHECK (free_shipping_threshold IS NULL OR free_shipping_threshold > 0),
    CONSTRAINT shipping_rates_threshold_amount_check CHECK (free_shipping_threshold IS NULL OR amount > 0),
    CONSTRAINT shipping_rates_currency_check CHECK (currency IN ('TWD')),
    CONSTRAINT shipping_rates_transit_days_check CHECK (transit_days_min >= 1 AND transit_days_max >= transit_days_min AND transit_days_max <= 90),
    CONSTRAINT shipping_rates_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[zone_id, option_id]))
);

CREATE INDEX shipping_rates_option_id_idx ON shipping.shipping_rates (option_id);
