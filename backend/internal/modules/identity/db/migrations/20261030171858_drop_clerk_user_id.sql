ALTER TABLE "identity"."accounts" DROP COLUMN "clerk_user_id";
DO $$
BEGIN
  IF to_regclass('river.river_job') IS NOT NULL THEN
    DELETE FROM river.river_job WHERE kind = 'identity.clerk_user';
  END IF;
END
$$;
