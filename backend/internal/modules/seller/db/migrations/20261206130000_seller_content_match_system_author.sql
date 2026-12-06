ALTER TABLE seller.measures
    ALTER COLUMN created_by_admin_id DROP NOT NULL,
    ADD COLUMN system_cause TEXT,
    ADD COLUMN automated BOOLEAN NOT NULL DEFAULT FALSE,
    DROP CONSTRAINT measures_admin_check,
    ADD CONSTRAINT measures_system_cause_check CHECK (system_cause IN ('CONTENT_MATCH')),
    ADD CONSTRAINT measures_system_request_check CHECK (system_cause IS NULL OR request_id IS NOT NULL),
    ADD CONSTRAINT measures_admin_check CHECK (
        num_nonnulls(created_by_admin_id, system_cause) = 1 AND
        (system_cause IS NOT NULL) = automated AND
        (created_by_admin_id IS NULL OR created_by_admin_id > 0) AND
        (revoked_by_admin_id IS NULL OR revoked_by_admin_id > 0)
    );

DROP INDEX seller.measures_request;

CREATE UNIQUE INDEX measures_request_admin ON seller.measures (created_by_admin_id, request_id) WHERE system_cause IS NULL;
CREATE UNIQUE INDEX measures_request_system ON seller.measures (system_cause, request_id) WHERE system_cause IS NOT NULL;

ALTER TABLE seller.measure_revisions
    DROP CONSTRAINT measure_revisions_system_cause_check,
    ADD CONSTRAINT measure_revisions_system_cause_check CHECK (system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH'));
