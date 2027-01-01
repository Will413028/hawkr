SELECT (EXISTS (
          SELECT c.id AS "c.id"
          FROM social.comments AS c
          WHERE (((((c.actor_kind != 'BUYER') OR ((NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = $1::uuid AND ((blocked_buyer_id = c.actor_id))))) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = c.actor_id AND ((blocked_buyer_id = $2::uuid))))))) AND (c.id = $3::uuid)) AND (c.post_id = $4::uuid)) AND (c.parent_id IS NULL)) AND (c.counted OR (EXISTS (
                     SELECT r.id AS "r.id"
                     FROM social.comments AS r
                     WHERE (((r.actor_kind != 'BUYER') OR ((NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = $5::uuid AND ((blocked_buyer_id = r.actor_id))))) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = r.actor_id AND ((blocked_buyer_id = $6::uuid))))))) AND (r.parent_id = c.id)) AND r.counted
                )))
     )) AS "value";

-- args:
-- $1 = 00000000-0000-7000-800b-00000000002a
-- $2 = 00000000-0000-7000-800b-00000000002a
-- $3 = 018f0000-0000-7000-8000-000000000002
-- $4 = 018f0000-0000-7000-8000-000000000001
-- $5 = 00000000-0000-7000-800b-00000000002a
-- $6 = 00000000-0000-7000-800b-00000000002a
