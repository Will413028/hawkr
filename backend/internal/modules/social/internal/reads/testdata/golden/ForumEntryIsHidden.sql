SELECT (EXISTS (
          SELECT td.measure_id AS "td.measure_id"
          FROM social.content_takedowns AS td
          WHERE td.forum_entry_id = $1::uuid
     )) AS "value";

-- args:
-- $1 = 018f0000-0000-7000-8000-000000000001
