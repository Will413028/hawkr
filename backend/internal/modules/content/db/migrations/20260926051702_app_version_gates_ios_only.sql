DELETE FROM "content"."app_version_gates" WHERE "platform" = 'ANDROID';
ALTER TABLE "content"."app_version_gates" DROP CONSTRAINT "app_version_gates_platform_check", ADD CONSTRAINT "app_version_gates_platform_check" CHECK (platform = 'IOS'::text);
COMMENT ON COLUMN "content"."app_version_gates"."platform" IS 'App 平台 - AppPlatform（IOS）';
