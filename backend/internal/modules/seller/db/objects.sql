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

CREATE TYPE seller.effective_restriction AS (id UUID, account_id BIGINT, source_kind TEXT, source_id TEXT, affects_identity BOOLEAN);

CREATE FUNCTION seller.effective_restrictions(at TIMESTAMPTZ) RETURNS SETOF seller.effective_restriction
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT r.id, r.account_id, r.source_kind, r.source_id, r.affects_identity
    FROM seller.restrictions r
    WHERE r.lifted_at IS NULL AND r.starts_at <= at AND (r.ends_at IS NULL OR r.ends_at > at);
END;

CREATE TYPE seller.measure_identity_source AS (measure_id UUID, account_id BIGINT, kind TEXT, key_id TEXT, hash BYTEA, created_at TIMESTAMPTZ);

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

CREATE TYPE seller.measure_identity_hit AS (measure_id UUID, account_id BIGINT, field TEXT, created_at TIMESTAMPTZ);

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

CREATE TYPE seller.pub_store_standing AS (store_id BIGINT, account_id BIGINT, store_name TEXT, closed BOOLEAN, pii_purged_at TIMESTAMPTZ, created_at TIMESTAMPTZ);

CREATE FUNCTION seller.pub_store_standings() RETURNS SETOF seller.pub_store_standing
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT s.store_id, s.account_id, s.store_name, s.status = 'CLOSED', s.pii_purged_at, s.created_at
    FROM seller.stores s;
END;

CREATE TYPE seller.pub_bank_account_hit AS (source_id UUID, account_id BIGINT, first_hit_at TIMESTAMPTZ, store_id BIGINT, restricted BOOLEAN);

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

CREATE TYPE seller.pub_exposable_store AS (store_id BIGINT);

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
    account_id BIGINT,
    measure_id UUID,
    request_id UUID,
    kyc_application_id UUID,
    match_review_id UUID,
    store_id BIGINT,
    store_name TEXT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ
);

CREATE FUNCTION seller.account_sanction_lifted_at(lifted_account_id BIGINT, at TIMESTAMPTZ) RETURNS TIMESTAMPTZ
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
    SELECT 'KYC_APPLICATION'::text, k.application_id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint,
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
    account_id BIGINT,
    measure_id UUID,
    request_id UUID,
    kyc_application_id UUID,
    match_review_id UUID,
    store_id BIGINT,
    store_name TEXT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ
);

CREATE FUNCTION seller.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF seller.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT * FROM seller.review_kyc_application(at);
END;

CREATE TYPE seller.pub_retired_store AS (store_id BIGINT);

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
