SELECT p.id AS "id",
     p.store_id AS "store_id",
     p.published_at AS "published_at"
FROM social.posts AS p
WHERE (((((((p.status = 'PUBLISHED') AND (p.deleted_at IS NULL)) AND (NOT (EXISTS (
           SELECT td.post_id AS "td.post_id"
           FROM social.content_takedowns AS td
           WHERE td.post_id = p.id
      )))) AND (NOT (EXISTS (
           SELECT mh.post_id AS "mh.post_id"
           FROM social.match_holds AS mh
           WHERE mh.post_id = p.id
      )))) AND (EXISTS (SELECT 1 FROM seller.pub_exposable_stores($1::timestamp with time zone) AS pub WHERE pub.store_id = p.store_id))) AND (p.followers_notified_at IS NULL)) AND (p.published_at > $2::timestamp with time zone)) AND (ROW(p.published_at, p.id) > ROW($3::timestamp with time zone, $4::uuid))
ORDER BY p.published_at ASC, p.id ASC
LIMIT $5;

-- args:
-- $1 = 2026-10-23 12:00:00 +0000 UTC
-- $2 = 2026-10-16 12:00:00 +0000 UTC
-- $3 = 2026-10-23 12:00:00 +0000 UTC
-- $4 = 018f0000-0000-7000-8000-000000000001
-- $5 = 100
