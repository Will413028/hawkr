SELECT (EXISTS (
          SELECT c.id AS "c.id"
          FROM social.comments AS c
          WHERE (((c.id = $1::uuid) AND (c.post_id = $2::uuid)) AND (c.parent_id IS NULL)) AND (c.counted OR (EXISTS (
                     SELECT r.id AS "r.id"
                     FROM social.comments AS r
                     WHERE (r.parent_id = c.id) AND r.counted
                )))
     )) AS "value";

-- args:
-- $1 = 018f0000-0000-7000-8000-000000000002
-- $2 = 018f0000-0000-7000-8000-000000000001
