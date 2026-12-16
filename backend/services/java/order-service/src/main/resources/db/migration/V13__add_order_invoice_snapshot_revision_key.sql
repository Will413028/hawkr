ALTER TABLE order_invoice_snapshots
    ADD COLUMN revision_idempotency_key VARCHAR(64) NULL;

COMMENT ON COLUMN order_invoice_snapshots.revision_idempotency_key IS
    'B06/R03 更正的冪等鍵＝invoice-service 的 correction_id；CheckoutConfirm 寫的 v1 恆為 NULL';

CREATE UNIQUE INDEX uk_ois_revision_idem
    ON order_invoice_snapshots (order_no, revision_idempotency_key)
    WHERE revision_idempotency_key IS NOT NULL;
