ALTER TABLE "contentmatch"."bank_entries" DROP COLUMN "source_seq", ADD COLUMN "snapshot_id" uuid NOT NULL, ADD COLUMN "asset_id" uuid NOT NULL;
ALTER TABLE "contentmatch"."match_events" DROP COLUMN "samples_through", ADD COLUMN "content_asset_id" uuid NOT NULL;
ALTER TABLE "contentmatch"."match_releases" DROP COLUMN "samples_through", ADD COLUMN "sample_ids" uuid[] NOT NULL;
