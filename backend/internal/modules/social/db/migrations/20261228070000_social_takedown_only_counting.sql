CREATE OR REPLACE FUNCTION social.reevaluate_comments(ids UUID[]) RETURNS INTEGER
LANGUAGE sql
BEGIN ATOMIC
    SELECT 1 FROM social.comments WHERE id = ANY(ids) ORDER BY id FOR NO KEY UPDATE;
    SELECT 1 FROM social.post_stats WHERE post_id IN (SELECT post_id FROM social.comments WHERE id = ANY(ids)) ORDER BY post_id FOR UPDATE;
    SELECT 1 FROM social.comment_stats
        WHERE comment_id IN (SELECT parent_id FROM social.comments WHERE id = ANY(ids) AND parent_id IS NOT NULL) ORDER BY comment_id FOR UPDATE;
    WITH ev AS (
        SELECT c.id, c.counted AS was,
               (c.deleted_at IS NULL
                AND NOT EXISTS (SELECT 1 FROM social.content_takedowns AS t WHERE t.comment_id = c.id)
                AND NOT (c.actor_kind = 'BUYER' AND EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = c.actor_id))
               ) AS now_counted
          FROM social.comments AS c
         WHERE c.id = ANY(ids)
    ),
    ch AS (
        UPDATE social.comments AS c SET counted = ev.now_counted
          FROM ev
         WHERE c.id = ev.id AND ev.was <> ev.now_counted
        RETURNING c.post_id, c.parent_id, ev.now_counted::INTEGER - ev.was::INTEGER AS delta
    ),
    ps AS (
        UPDATE social.post_stats AS s SET comment_count = s.comment_count + d.delta
          FROM (SELECT post_id, sum(delta) AS delta FROM ch GROUP BY post_id) AS d
         WHERE s.post_id = d.post_id
        RETURNING 1
    ),
    cs AS (
        UPDATE social.comment_stats AS s SET reply_count = s.reply_count + d.delta
          FROM (SELECT parent_id, sum(delta) AS delta FROM ch WHERE parent_id IS NOT NULL GROUP BY parent_id) AS d
         WHERE s.comment_id = d.parent_id
        RETURNING 1
    )
    SELECT count(*)::INTEGER FROM ch;
END;
CREATE OR REPLACE FUNCTION social.reevaluate_forum_entries(ids UUID[]) RETURNS INTEGER
LANGUAGE sql
BEGIN ATOMIC
    SELECT 1 FROM social.forum_entries WHERE id = ANY(ids) ORDER BY id FOR NO KEY UPDATE;
    SELECT 1 FROM social.forum_entry_stats
        WHERE forum_entry_id IN (SELECT parent_id FROM social.forum_entries WHERE id = ANY(ids) AND parent_id IS NOT NULL) ORDER BY forum_entry_id FOR UPDATE;
    WITH ev AS (
        SELECT c.id, c.counted AS was,
               (c.deleted_at IS NULL
                AND NOT EXISTS (SELECT 1 FROM social.content_takedowns AS t WHERE t.forum_entry_id = c.id)
                AND NOT (c.actor_kind = 'BUYER' AND EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = c.actor_id))
               ) AS now_counted
          FROM social.forum_entries AS c
         WHERE c.id = ANY(ids)
    ),
    ch AS (
        UPDATE social.forum_entries AS c SET counted = ev.now_counted
          FROM ev
         WHERE c.id = ev.id AND ev.was <> ev.now_counted
        RETURNING c.parent_id, ev.now_counted::INTEGER - ev.was::INTEGER AS delta
    ),
    cs AS (
        UPDATE social.forum_entry_stats AS s SET reply_count = s.reply_count + d.delta
          FROM (SELECT parent_id, sum(delta) AS delta FROM ch WHERE parent_id IS NOT NULL GROUP BY parent_id) AS d
         WHERE s.forum_entry_id = d.parent_id
        RETURNING 1
    )
    SELECT count(*)::INTEGER FROM ch;
END;
DROP TRIGGER hides_after_change ON social.hides;
DROP FUNCTION social.hides_after_change();
