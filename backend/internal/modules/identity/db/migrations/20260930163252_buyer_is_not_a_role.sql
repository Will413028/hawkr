DELETE FROM "identity"."account_roles" WHERE "role" = 'BUYER';
ALTER TABLE "identity"."account_roles" DROP CONSTRAINT "account_roles_role_check", ADD CONSTRAINT "account_roles_role_check" CHECK (role = 'SELLER'::text);
