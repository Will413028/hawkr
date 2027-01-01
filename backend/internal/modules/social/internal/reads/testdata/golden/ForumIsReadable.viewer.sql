SELECT ((EXISTS (SELECT 1 FROM seller.pub_exposable_stores($1::timestamp with time zone) AS pub WHERE pub.store_id = $2::uuid)) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_stores() AS pub WHERE pub.blocker_buyer_id = $3::uuid AND ((store_id = $4::uuid)))))) AS "value";

-- args:
-- $1 = 2026-10-23 12:00:00 +0000 UTC
-- $2 = 018f0000-0000-7000-8000-000000000007
-- $3 = 00000000-0000-7000-800b-00000000002a
-- $4 = 018f0000-0000-7000-8000-000000000007
