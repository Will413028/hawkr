CREATE OR REPLACE FUNCTION social.comment_likes_maintain_stats() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE social.comment_stats SET like_count = like_count + 1 WHERE comment_id = NEW.comment_id
            AND NOT (NEW.actor_kind = 'BUYER' AND EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = NEW.actor_id));
    ELSIF TG_OP = 'DELETE' THEN
        UPDATE social.comment_stats SET like_count = like_count - 1 WHERE comment_id = OLD.comment_id
            AND NOT (OLD.actor_kind = 'BUYER' AND EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = OLD.actor_id));
    END IF;
    RETURN NULL;
END;
$$;

CREATE OR REPLACE FUNCTION social.post_likes_maintain_stats() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE social.post_stats SET like_count = like_count + 1 WHERE post_id = NEW.post_id
            AND NOT EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = NEW.buyer_id);
    ELSIF TG_OP = 'DELETE' THEN
        UPDATE social.post_stats SET like_count = like_count - 1 WHERE post_id = OLD.post_id
            AND NOT EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = OLD.buyer_id);
    END IF;
    RETURN NULL;
END;
$$;

CREATE OR REPLACE FUNCTION social.post_shares_maintain_stats() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        UPDATE social.post_stats SET share_count = share_count + 1 WHERE post_id = NEW.post_id
            AND NOT EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = NEW.buyer_id);
    ELSIF TG_OP = 'DELETE' THEN
        UPDATE social.post_stats SET share_count = share_count - 1 WHERE post_id = OLD.post_id
            AND NOT EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = OLD.buyer_id);
    END IF;
    RETURN NULL;
END;
$$;

UPDATE social.post_stats AS s SET like_count = s.like_count - d.n
FROM (SELECT l.post_id, count(*) AS n FROM social.post_likes AS l JOIN social.inactive_authors AS ia ON ia.buyer_id = l.buyer_id GROUP BY l.post_id) AS d
WHERE s.post_id = d.post_id;

UPDATE social.post_stats AS s SET share_count = s.share_count - d.n
FROM (SELECT sh.post_id, count(*) AS n FROM social.post_shares AS sh JOIN social.inactive_authors AS ia ON ia.buyer_id = sh.buyer_id GROUP BY sh.post_id) AS d
WHERE s.post_id = d.post_id;

UPDATE social.comment_stats AS s SET like_count = s.like_count - d.n
FROM (SELECT l.comment_id, count(*) AS n FROM social.comment_likes AS l JOIN social.inactive_authors AS ia ON ia.buyer_id = l.actor_id WHERE l.actor_kind = 'BUYER' GROUP BY l.comment_id) AS d
WHERE s.comment_id = d.comment_id;
