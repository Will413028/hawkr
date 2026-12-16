ALTER TABLE refund_tasks
    ADD COLUMN resync_at TIMESTAMPTZ;

COMMENT ON COLUMN refund_tasks.resync_at IS
    'issue #2294 L5：RefundSyncWorker 補發事件的租約到期時間（非「已補發旗標」）。NULL 或 <= NOW() 表示可搶佔。';

CREATE INDEX idx_refund_tasks_resync ON refund_tasks (updated_at, resync_at)
    WHERE status = '20';

ALTER TABLE aftersale_cases
    ADD COLUMN return_stuck_alerted_at TIMESTAMPTZ;

COMMENT ON COLUMN aftersale_cases.return_stuck_alerted_at IS
    'issue #2294 L6：RETURN_STUCK 卡死告警的租約到期時間（非「已告警旗標」——卡死沒解除就該一直吵，租約到期會再發）。NULL 或 <= NOW() 表示可搶佔。';

CREATE INDEX idx_aftersale_cases_return_stuck ON aftersale_cases (updated_at, return_stuck_alerted_at)
    WHERE status = '25';

ALTER TABLE aftersale_cases
    ADD COLUMN label_retry_at TIMESTAMPTZ;

COMMENT ON COLUMN aftersale_cases.label_retry_at IS
    'issue #2294 L7：7-11 退貨代碼自動重試的租約到期時間（非「已重試旗標」——旗標是 label_retry_count，而它只在 gRPC 確認成功後才寫）。三態：NULL=從未嘗試過（不算耗盡）、過去時間=嘗試過但無人持有（可搶佔且算耗盡）、未來時間=嘗試中。一旦 claim 過即不得回到 NULL（唯一例外＝ops reset）。';
