DROP INDEX IF EXISTS uk_aftersale_cases_active_order;
CREATE UNIQUE INDEX uk_aftersale_cases_active_order ON aftersale_cases (order_no)
    WHERE status NOT IN ('50', '70', '71');
