ALTER TABLE coupon_consumption_tasks
    ADD COLUMN task_type VARCHAR(16) NOT NULL DEFAULT 'CONSUME';

ALTER TABLE coupon_consumption_tasks
    ADD CONSTRAINT chk_coupon_consumption_task_type CHECK (task_type IN ('CONSUME', 'RELEASE'));

ALTER TABLE coupon_consumption_tasks ALTER COLUMN coupon_instance_id DROP NOT NULL;
ALTER TABLE coupon_consumption_tasks ALTER COLUMN buyer_id DROP NOT NULL;

ALTER TABLE coupon_consumption_tasks DROP CONSTRAINT uk_coupon_consumption_order_coupon;
ALTER TABLE coupon_consumption_tasks
    ADD CONSTRAINT uk_coupon_consumption_order_type UNIQUE (order_no, task_type);
