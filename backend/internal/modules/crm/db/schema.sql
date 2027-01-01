
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA crm;

CREATE TABLE crm.customers (
    store_id      UUID      NOT NULL,
    buyer_id      UUID      NOT NULL,
    customer_type TEXT        NOT NULL DEFAULT 'NORMAL',
    updated_at    TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (store_id, buyer_id),
    CONSTRAINT customers_type_check CHECK (customer_type IN ('NORMAL', 'VIP')),
    CONSTRAINT customers_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id, buyer_id]))
);
CREATE INDEX customers_by_buyer ON crm.customers (buyer_id);

CREATE TABLE crm.tags (
    id         UUID        PRIMARY KEY,
    store_id   UUID      NOT NULL,
    name       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT tags_store_name_key UNIQUE (store_id, name),
    CONSTRAINT tags_store_id_key UNIQUE (store_id, id),
    CONSTRAINT tags_name_check CHECK (char_length(name) >= 1 AND char_length(name) <= 50 AND name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT tags_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, store_id]))
);

CREATE TABLE crm.customer_tags (
    store_id   UUID      NOT NULL,
    buyer_id   UUID      NOT NULL,
    tag_id     UUID        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (store_id, buyer_id, tag_id),
    CONSTRAINT customer_tags_tag_fkey FOREIGN KEY (store_id, tag_id) REFERENCES crm.tags (store_id, id) ON DELETE CASCADE,
    CONSTRAINT customer_tags_customer_fkey FOREIGN KEY (store_id, buyer_id) REFERENCES crm.customers (store_id, buyer_id) ON DELETE CASCADE,
    CONSTRAINT customer_tags_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id, buyer_id, tag_id]))
);
CREATE INDEX customer_tags_by_tag ON crm.customer_tags (store_id, tag_id, buyer_id);
