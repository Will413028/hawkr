DROP TABLE "identity"."apple_tokens";
DO $$
BEGIN
  IF to_regclass('river.river_job') IS NOT NULL THEN
    DELETE FROM river.river_job
    WHERE kind IN ('identity.exchange_apple_code', 'identity.save_apple_token', 'identity.revoke_apple_token');
  END IF;
END
$$;
