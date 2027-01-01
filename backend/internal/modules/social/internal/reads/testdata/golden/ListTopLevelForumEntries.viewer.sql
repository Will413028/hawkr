SELECT c.id AS "id",
     c.store_id AS "store_id",
     c.parent_id AS "parent_id",
     c.reply_to_id AS "reply_to_id",
     (CASE WHEN v.visible THEN 'VISIBLE' WHEN (c.deleted_at IS NOT NULL) OR (EXISTS (
          SELECT ia.buyer_id AS "ia.buyer_id"
          FROM social.inactive_authors AS ia
          WHERE (ia.buyer_id = c.actor_id) AND (c.actor_kind = 'BUYER')
     )) THEN 'DELETED' ELSE 'HIDDEN' END) AS "state",
     COALESCE((CASE WHEN v.visible THEN c.actor_kind END), $1::text) AS "actor_kind",
     COALESCE((CASE WHEN v.visible THEN c.actor_id END), $2::uuid) AS "actor_id",
     COALESCE((CASE WHEN v.visible THEN c.body END), $3::text) AS "body",
     c.created_at AS "created_at",
     c.updated_at AS "updated_at",
     c.version AS "version",
     s.reply_count AS "reply_count"
FROM social.forum_entries AS c
     INNER JOIN social.forum_entry_stats AS s ON (s.forum_entry_id = c.id)
     CROSS JOIN LATERAL (
          SELECT c.counted AS "visible"
     ) AS v
WHERE ((((((c.actor_kind != 'BUYER') OR ((NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = $4::uuid AND ((blocked_buyer_id = c.actor_id))))) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = c.actor_id AND ((blocked_buyer_id = $5::uuid))))))) AND (c.store_id = $6::uuid)) AND (c.parent_id IS NULL)) AND ((EXISTS (SELECT 1 FROM seller.pub_exposable_stores($7::timestamp with time zone) AS pub WHERE pub.store_id = $8::uuid)) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_stores() AS pub WHERE pub.blocker_buyer_id = $9::uuid AND ((store_id = $10::uuid))))))) AND (v.visible OR (EXISTS (
           SELECT r.id AS "r.id"
           FROM social.forum_entries AS r
           WHERE (((r.actor_kind != 'BUYER') OR ((NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = $11::uuid AND ((blocked_buyer_id = r.actor_id))))) AND (NOT (EXISTS (SELECT 1 FROM buyer.pub_blocked_buyers() AS pub WHERE pub.blocker_buyer_id = r.actor_id AND ((blocked_buyer_id = $12::uuid))))))) AND (r.parent_id = c.id)) AND r.counted
      )))) AND (ROW(c.created_at, c.id) > ROW($13::timestamp with time zone, $14::uuid))
ORDER BY c.created_at ASC, c.id ASC
LIMIT $15;

-- args:
-- $1 = 
-- $2 = 00000000-0000-0000-0000-000000000000
-- $3 = 
-- $4 = 00000000-0000-7000-800b-00000000002a
-- $5 = 00000000-0000-7000-800b-00000000002a
-- $6 = 018f0000-0000-7000-8000-000000000007
-- $7 = 2026-10-23 12:00:00 +0000 UTC
-- $8 = 018f0000-0000-7000-8000-000000000007
-- $9 = 00000000-0000-7000-800b-00000000002a
-- $10 = 018f0000-0000-7000-8000-000000000007
-- $11 = 00000000-0000-7000-800b-00000000002a
-- $12 = 00000000-0000-7000-800b-00000000002a
-- $13 = 2026-10-23 12:00:00 +0000 UTC
-- $14 = 018f0000-0000-7000-8000-000000000001
-- $15 = 51
