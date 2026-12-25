CREATE FUNCTION payment.earnings_entries_append_only() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'payment.earnings_entries 只能新增，不能改或刪（明細 %）', OLD.id USING ERRCODE = 'check_violation';
END;
$$;

CREATE TRIGGER earnings_entries_append_only BEFORE UPDATE OR DELETE ON payment.earnings_entries
    FOR EACH ROW EXECUTE FUNCTION payment.earnings_entries_append_only();
