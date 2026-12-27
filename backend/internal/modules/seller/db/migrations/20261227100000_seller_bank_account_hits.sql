DROP FUNCTION seller.pub_identity_hits(timestamptz);
DROP TYPE seller.pub_identity_hit;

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
        ORDER BY s.store_id DESC
        LIMIT 1
    ) st
    WHERE h.field = 'BANK_FINGERPRINT'
    GROUP BY h.measure_id, h.account_id, st.store_id;
END;
