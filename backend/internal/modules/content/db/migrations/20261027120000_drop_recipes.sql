DROP TABLE "content"."recipe_ingredients";
DROP TABLE "content"."recipe_steps";
DROP TABLE "content"."recipes";
DELETE FROM "content"."media_ref_sync" WHERE "ref_type" = '7119';
DELETE FROM "content"."retired_assets" WHERE "ref_type" = '7119';
