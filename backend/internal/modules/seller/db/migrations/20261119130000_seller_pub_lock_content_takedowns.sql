CREATE FUNCTION seller.pub_lock_content_takedowns(p_measure_id UUID) RETURNS SETOF seller.pub_content_takedown
LANGUAGE sql VOLATILE
BEGIN ATOMIC
    SELECT c.measure_id, c.content_kind, c.content_id
    FROM seller.measures m
    JOIN seller.measure_contents c ON c.measure_id = m.id
    WHERE m.id = p_measure_id AND m.status = 'ENFORCED' AND m.kind = 'CONTENT_TAKEDOWN'
    ORDER BY c.content_kind, c.content_id
    FOR SHARE OF m, c;
END;
