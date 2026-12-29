DELETE FROM "contentmatch"."match_releases";
DELETE FROM "contentmatch"."bank_entries";
ALTER TABLE "contentmatch"."bank_entries" DROP COLUMN "source_seq", ADD COLUMN "snapshot_id" uuid NOT NULL, ADD COLUMN "asset_id" uuid NOT NULL;
ALTER TABLE "contentmatch"."match_events" DROP COLUMN "samples_through", ADD COLUMN "content_asset_id" uuid NOT NULL DEFAULT '00000000-0000-0000-0000-000000000000';
ALTER TABLE "contentmatch"."match_events" ALTER COLUMN "content_asset_id" DROP DEFAULT;
ALTER TABLE "contentmatch"."match_releases" DROP COLUMN "samples_through", ADD COLUMN "sample_ids" uuid[] NOT NULL;
