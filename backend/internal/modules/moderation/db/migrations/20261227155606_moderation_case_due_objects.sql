CREATE OR REPLACE FUNCTION moderation.review_moderation_case(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'MODERATION_CASE'::text, c.id::text, NULL::uuid, c.id, NULL::uuid, NULL::uuid, NULL::smallint, NULL::bigint,
           NULL::uuid, NULL::uuid, NULL::uuid, NULL::bigint,
           c.due_at - INTERVAL '24 hours', c.due_at
    FROM moderation.cases c
    WHERE c.closed_at IS NULL AND c.paused_at IS NULL;
END;
