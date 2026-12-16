DROP INDEX seller.measures_linked_source;
DROP INDEX seller.measures_source;

ALTER TABLE seller.measures
    DROP CONSTRAINT measures_source_check,
    DROP CONSTRAINT measures_admin_check,
    DROP CONSTRAINT measures_revoked_check,
    DROP CONSTRAINT measures_revoked_reason_check,
    DROP CONSTRAINT measures_current_revision_fkey,
    DROP CONSTRAINT measures_lead_finding_fkey;

ALTER TABLE seller.measures RENAME COLUMN source_measure_id TO derived_from_measure_id;

ALTER TABLE seller.measures RENAME CONSTRAINT measures_source_measure_id_fkey TO measures_derived_from_measure_id_fkey;

ALTER TABLE seller.measures
    ADD COLUMN derivation TEXT,
    ADD COLUMN automated_detection BOOLEAN,
    ADD COLUMN automated_decision TEXT,
    ADD COLUMN revoked_by_system_cause TEXT,
    ADD COLUMN revoked_cascade_from_measure_id UUID;

ALTER TABLE seller.violations
    DROP CONSTRAINT violations_admin_check,
    DROP CONSTRAINT violations_revoked_check,
    DROP CONSTRAINT violations_revoked_reason_check,
    ADD COLUMN revoked_by_system_cause TEXT,
    ADD COLUMN revoked_cascade_from_measure_id UUID;

ALTER TABLE seller.measure_requests
    DROP CONSTRAINT measure_requests_decision_check,
    ADD CONSTRAINT measure_requests_decision_check CHECK (
        (state = 'PENDING' AND decision_reason IS NULL AND decided_by_admin_id IS NULL AND decided_at IS NULL AND close_cause IS NULL) OR
        (state IN ('ACCEPTED', 'REJECTED') AND decision_reason IS NOT NULL AND char_length(decision_reason) BETWEEN 1 AND 2000 AND
         decided_by_admin_id IS NOT NULL AND decided_by_admin_id > 0 AND decided_at IS NOT NULL AND decided_at >= submitted_at AND
         close_cause IS NULL) OR
        (state = 'CLOSED' AND decision_reason IS NULL AND close_cause IS NOT NULL AND (decided_by_admin_id IS NULL OR decided_by_admin_id > 0) AND
         decided_at IS NOT NULL AND decided_at >= submitted_at)
    );

DO $$
DECLARE
    unresolved_ids TEXT;
BEGIN
    WITH RECURSIVE finding_roots AS (
        SELECT m.id,
               count(DISTINCT v.origin_measure_id) AS root_count,
               (array_agg(DISTINCT v.origin_measure_id ORDER BY v.origin_measure_id))[1] AS parent_id
        FROM seller.measures m
        LEFT JOIN seller.measure_findings mf ON mf.measure_id = m.id
        LEFT JOIN seller.violations v ON v.id = mf.violation_id AND v.status = 'REVOKED' AND v.revoked_at = m.revoked_at AND v.origin_measure_id <> m.id
        WHERE m.revoked_reason = 'FINDING_REVOKED'
        GROUP BY m.id
    ), cascade_parents AS (
        SELECT m.id, m.derived_from_measure_id AS parent_id
        FROM seller.measures m
        WHERE m.revoked_reason = 'SOURCE_REVOKED'
        UNION ALL
        SELECT fr.id, fr.parent_id
        FROM finding_roots fr
    ), root_chain (id, parent_id) AS (
        SELECT id, parent_id
        FROM cascade_parents
        UNION
        SELECT chain.id, parent.parent_id
        FROM root_chain chain
        JOIN cascade_parents parent ON parent.id = chain.parent_id
    ), cascade_roots AS (
        SELECT chain.id, chain.parent_id AS root_id
        FROM root_chain chain
        WHERE NOT EXISTS (
            SELECT 1
            FROM cascade_parents parent
            WHERE parent.id = chain.parent_id
        )
    ), unresolved AS (
        SELECT m.id
        FROM seller.measures m
        WHERE m.revoked_reason = 'SOURCE_REVOKED' AND m.derived_from_measure_id IS NULL
        UNION
        SELECT fr.id
        FROM finding_roots fr
        WHERE fr.root_count <> 1
        UNION
        SELECT parents.id
        FROM cascade_parents parents
        LEFT JOIN cascade_roots roots ON roots.id = parents.id
        GROUP BY parents.id
        HAVING count(roots.root_id) <> 1
    )
    SELECT string_agg(id::TEXT, ', ' ORDER BY id)
    INTO unresolved_ids
    FROM unresolved;

    IF unresolved_ids IS NOT NULL THEN
        RAISE EXCEPTION 'cannot derive cascade root for revoked measures: %', unresolved_ids;
    END IF;
END;
$$;

UPDATE seller.measures
SET derivation = 'LINKED_ACCOUNT'
WHERE derived_from_measure_id IS NOT NULL;

UPDATE seller.measures
SET automated_detection = automated,
    automated_decision = CASE WHEN automated THEN 'FULLY' ELSE 'NOT' END;

WITH RECURSIVE finding_roots AS (
    SELECT m.id,
           (array_agg(DISTINCT v.origin_measure_id ORDER BY v.origin_measure_id))[1] AS parent_id
    FROM seller.measures m
    LEFT JOIN seller.measure_findings mf ON mf.measure_id = m.id
    LEFT JOIN seller.violations v ON v.id = mf.violation_id AND v.status = 'REVOKED' AND v.revoked_at = m.revoked_at AND v.origin_measure_id <> m.id
    WHERE m.revoked_reason = 'FINDING_REVOKED'
    GROUP BY m.id
), cascade_parents AS (
    SELECT m.id, m.derived_from_measure_id AS parent_id
    FROM seller.measures m
    WHERE m.revoked_reason = 'SOURCE_REVOKED'
    UNION ALL
    SELECT fr.id, fr.parent_id
    FROM finding_roots fr
), root_chain (id, parent_id) AS (
    SELECT id, parent_id
    FROM cascade_parents
    UNION
    SELECT chain.id, parent.parent_id
    FROM root_chain chain
    JOIN cascade_parents parent ON parent.id = chain.parent_id
), cascade_roots AS (
    SELECT chain.id, chain.parent_id AS root_id
    FROM root_chain chain
    WHERE NOT EXISTS (
        SELECT 1
        FROM cascade_parents parent
        WHERE parent.id = chain.parent_id
    )
)
UPDATE seller.measures m
SET revoked_reason = 'CASCADED',
    revoked_cascade_from_measure_id = roots.root_id
FROM cascade_roots roots
WHERE m.id = roots.id;

SET CONSTRAINTS ALL IMMEDIATE;

ALTER TABLE seller.measures
    ALTER COLUMN automated_detection SET DEFAULT FALSE,
    ALTER COLUMN automated_detection SET NOT NULL,
    ALTER COLUMN automated_decision SET DEFAULT 'NOT',
    ALTER COLUMN automated_decision SET NOT NULL,
    DROP COLUMN automated,
    ADD CONSTRAINT measures_automated_check CHECK (
        (system_cause IS NOT NULL AND automated_detection AND automated_decision IN ('FULLY', 'PARTIALLY')) OR
        (system_cause IS NULL AND automated_decision = 'NOT')
    ),
    ADD CONSTRAINT measures_derivation_check CHECK (
        (derived_from_measure_id IS NULL) = (derivation IS NULL) AND
        derivation IN ('LINKED_ACCOUNT', 'CONTENT_MATCH') AND
        (derivation IS NOT DISTINCT FROM 'LINKED_ACCOUNT') = (termination_ground IS NOT DISTINCT FROM 'LINKED_ACCOUNT') AND
        (derivation IS DISTINCT FROM 'CONTENT_MATCH' OR kind = 'CONTENT_TAKEDOWN')
    ),
    ADD CONSTRAINT measures_revoked_reason_check CHECK (
        revoked_reason IN ('APPEAL_ACCEPTED', 'ADMIN_CORRECTION', 'EXTERNAL_DECISION', 'OTHER', 'CASCADED')
    ),
    ADD CONSTRAINT measures_revoked_check CHECK (
        (status = 'REVOKED') = (revoked_at IS NOT NULL) AND
        (revoked_at IS NULL) = (revoked_reason IS NULL) AND
        ((revoked_at IS NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 0) OR
         (revoked_at IS NOT NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 1)) AND
        (revoked_reason IS NOT NULL AND revoked_reason = 'CASCADED') IS NOT DISTINCT FROM (revoked_cascade_from_measure_id IS NOT NULL) AND
        (revoked_at IS NULL OR revoked_at >= created_at)
    ),
    ADD CONSTRAINT measures_admin_check CHECK (
        num_nonnulls(created_by_admin_id, system_cause) = 1 AND
        (created_by_admin_id IS NULL OR created_by_admin_id > 0) AND
        (revoked_by_admin_id IS NULL OR revoked_by_admin_id > 0) AND
        revoked_by_system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH', 'MEASURE_ENDED')
    ),
    ADD CONSTRAINT measures_revoked_cascade_from_measure_id_fkey
        FOREIGN KEY (revoked_cascade_from_measure_id) REFERENCES seller.measures (id),
    ADD CONSTRAINT measures_current_revision_fkey FOREIGN KEY (id, current_revision)
        REFERENCES seller.measure_revisions (measure_id, revision) DEFERRABLE INITIALLY DEFERRED,
    ADD CONSTRAINT measures_lead_finding_fkey FOREIGN KEY (id, lead_finding_id)
        REFERENCES seller.measure_findings (measure_id, violation_id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE seller.violations
    ADD CONSTRAINT violations_revoked_reason_check CHECK (
        revoked_reason IN ('APPEAL_ACCEPTED', 'ADMIN_CORRECTION', 'EXTERNAL_DECISION', 'OTHER', 'CASCADED')
    ),
    ADD CONSTRAINT violations_revoked_check CHECK (
        (status = 'REVOKED') = (revoked_at IS NOT NULL) AND
        (revoked_at IS NULL) = (revoked_reason IS NULL) AND
        ((revoked_at IS NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 0) OR
         (revoked_at IS NOT NULL AND num_nonnulls(revoked_by_admin_id, revoked_by_system_cause) = 1)) AND
        (revoked_reason IS NOT NULL AND revoked_reason = 'CASCADED') IS NOT DISTINCT FROM (revoked_cascade_from_measure_id IS NOT NULL) AND
        (revoked_at IS NULL OR revoked_at >= created_at)
    ),
    ADD CONSTRAINT violations_admin_check CHECK (
        created_by_admin_id > 0 AND
        (revoked_by_admin_id IS NULL OR revoked_by_admin_id > 0) AND
        revoked_by_system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH', 'MEASURE_ENDED')
    ),
    ADD CONSTRAINT violations_revoked_cascade_from_measure_fkey
        FOREIGN KEY (revoked_cascade_from_measure_id) REFERENCES seller.measures (id);

CREATE INDEX measures_source ON seller.measures (derived_from_measure_id) WHERE derived_from_measure_id IS NOT NULL;
CREATE UNIQUE INDEX measures_linked_source ON seller.measures (derived_from_measure_id, account_id)
    WHERE derivation = 'LINKED_ACCOUNT' AND status = 'ENFORCED';
