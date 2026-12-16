ALTER TABLE refund_tasks
    ADD COLUMN IF NOT EXISTS refund_outcome VARCHAR(32);

ALTER TABLE refund_tasks
    ADD CONSTRAINT chk_refund_tasks_outcome_for_case
    CHECK ((case_no IS NULL) OR (refund_outcome IS NOT NULL)) NOT VALID;
