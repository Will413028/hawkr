CREATE FUNCTION seller.account_sanction_lifted_at(lifted_account_id BIGINT, at TIMESTAMPTZ) RETURNS TIMESTAMPTZ
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT max(least(m.ends_at, CASE WHEN m.status = 'REVOKED' THEN m.revoked_at END))
    FROM seller.measures m
    WHERE m.account_id = lifted_account_id AND m.kind IN ('SUSPENSION', 'TERMINATION')
      AND least(m.ends_at, CASE WHEN m.status = 'REVOKED' THEN m.revoked_at END) <= at
      AND least(m.ends_at, CASE WHEN m.status = 'REVOKED' THEN m.revoked_at END) > m.starts_at;
END;

CREATE OR REPLACE FUNCTION seller.review_food_registration(at TIMESTAMPTZ) RETURNS SETOF seller.review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'FOOD_REGISTRATION'::text, f.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint,
           NULL::uuid, NULL::uuid, f.id, NULL::uuid, f.store_id, COALESCE(s.store_name, ''),
           greatest(f.submitted_at, k.decided_at, (SELECT max(c.reopened_at) FROM seller.store_closures c WHERE c.store_id = f.store_id)),
           greatest(f.submitted_at, k.decided_at, (SELECT max(c.reopened_at) FROM seller.store_closures c WHERE c.store_id = f.store_id)) + INTERVAL '168 hours'
    FROM seller.food_registrations f
    JOIN seller.stores s ON s.store_id = f.store_id
    JOIN seller.kyc_applications k ON k.store_id = f.store_id AND k.status = 'APPROVED'
    WHERE f.state = 'PENDING' AND s.status = 'ACTIVE';
END;

CREATE OR REPLACE FUNCTION seller.review_kyc_application(at TIMESTAMPTZ) RETURNS SETOF seller.review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'KYC_APPLICATION'::text, k.application_id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint,
           NULL::uuid, NULL::uuid, NULL::uuid, k.application_id, k.store_id, COALESCE(s.store_name, ''),
           greatest(k.submitted_at, (SELECT max(c.reopened_at) FROM seller.store_closures c WHERE c.store_id = k.store_id), seller.account_sanction_lifted_at(s.account_id, at)),
           greatest(k.submitted_at, (SELECT max(c.reopened_at) FROM seller.store_closures c WHERE c.store_id = k.store_id), seller.account_sanction_lifted_at(s.account_id, at)) + INTERVAL '168 hours'
    FROM seller.kyc_applications k
    JOIN seller.stores s ON s.store_id = k.store_id
    WHERE k.status = 'SUBMITTED' AND s.status = 'ACTIVE'
      AND NOT EXISTS (SELECT 1 FROM seller.effective_measures(at) e WHERE e.account_id = s.account_id);
END;
