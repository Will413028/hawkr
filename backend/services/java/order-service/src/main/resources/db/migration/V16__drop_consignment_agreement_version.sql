DO $$
DECLARE
    stale_count bigint;
BEGIN
    SELECT count(*) INTO stale_count
    FROM orders
    WHERE consignment_agreement_version IS NOT NULL;

    IF stale_count > 0 THEN
        RAISE EXCEPTION
            'consignment_agreement_version 有 % 列非空，與「從未建出代銷訂單」的前提矛盾',
            stale_count;
    END IF;
END $$;

ALTER TABLE orders DROP CONSTRAINT IF EXISTS chk_orders_consignment_agreement;
ALTER TABLE orders DROP COLUMN IF EXISTS consignment_agreement_version;
