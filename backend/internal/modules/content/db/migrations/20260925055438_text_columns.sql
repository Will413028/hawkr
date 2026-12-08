ALTER TABLE "content"."app_version_gates" ALTER COLUMN "app_type" TYPE text, ALTER COLUMN "platform" TYPE text, ALTER COLUMN "minimum_version" TYPE text, ALTER COLUMN "notice_title" TYPE text, ALTER COLUMN "notice_title" SET DEFAULT '';
ALTER TABLE "content"."banners" ALTER COLUMN "title" TYPE text, ALTER COLUMN "button_text" TYPE text, ALTER COLUMN "button_text" SET DEFAULT '';
ALTER TABLE "content"."recipe_ingredients" ALTER COLUMN "name" TYPE text, ALTER COLUMN "amount" TYPE text, ALTER COLUMN "amount" SET DEFAULT '';
ALTER TABLE "content"."recipes" ALTER COLUMN "title" TYPE text, ALTER COLUMN "category" TYPE text, ALTER COLUMN "category" SET DEFAULT '';
ALTER TABLE "content"."site_contents" ALTER COLUMN "content_key" TYPE text, ALTER COLUMN "label" TYPE text, ALTER COLUMN "label" SET DEFAULT '';
