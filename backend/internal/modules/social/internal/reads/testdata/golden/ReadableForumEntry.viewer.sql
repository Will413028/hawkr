SELECT e.store_id AS "store_id"
FROM social.forum_entries AS e
WHERE (((((e.actor_kind != 'BUYER') OR ((NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = $1::uuid AND ((blocked_buyer_id = e.actor_id))))) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = e.actor_id AND ((blocked_buyer_id = $2::uuid))))))) AND (e.id = $3::uuid)) AND e.counted) AND ((EXISTS (SELECT 1 FROM seller.pub_exposable_stores($4::timestamp with time zone) AS pub WHERE pub.store_id = e.store_id)) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_stores() AS pub WHERE pub.blocker_buyer_id = $5::uuid AND ((store_id = e.store_id))))))) AND ((e.parent_id IS NULL) OR (EXISTS (
           SELECT pe.id AS "pe.id"
           FROM social.forum_entries AS pe
           WHERE ((pe.actor_kind != 'BUYER') OR ((NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = $6::uuid AND ((blocked_buyer_id = pe.actor_id))))) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = pe.actor_id AND ((blocked_buyer_id = $7::uuid))))))) AND (pe.id = e.parent_id)
      )));

-- args:
-- $1 = 00000000-0000-7000-800b-00000000002a
-- $2 = 00000000-0000-7000-800b-00000000002a
-- $3 = 018f0000-0000-7000-8000-000000000001
-- $4 = 2026-10-23 12:00:00 +0000 UTC
-- $5 = 00000000-0000-7000-800b-00000000002a
-- $6 = 00000000-0000-7000-800b-00000000002a
-- $7 = 00000000-0000-7000-800b-00000000002a
