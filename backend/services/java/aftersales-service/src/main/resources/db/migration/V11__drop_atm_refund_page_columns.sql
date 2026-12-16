ALTER TABLE refund_tasks
    DROP COLUMN mer_id,
    DROP COLUMN estimated_refund_date,
    DROP COLUMN bank_date,
    DROP COLUMN client_type,
    DROP COLUMN app_type,
    DROP COLUMN current_attempt;

ALTER TABLE refund_tasks RENAME COLUMN payuni_status TO provider_status;
ALTER TABLE refund_tasks RENAME COLUMN payuni_message TO provider_message;
