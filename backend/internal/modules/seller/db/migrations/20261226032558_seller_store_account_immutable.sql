CREATE FUNCTION seller.stores_account_immutable() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.account_id IS DISTINCT FROM OLD.account_id THEN
        RAISE EXCEPTION 'seller.stores 的擁有者帳號不能改（店家 %）', OLD.store_id USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER stores_account_immutable BEFORE UPDATE OF account_id ON seller.stores
    FOR EACH ROW EXECUTE FUNCTION seller.stores_account_immutable();
