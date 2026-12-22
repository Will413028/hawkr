DELETE FROM "procurement"."buyer_quote_acceptances";
ALTER TABLE "procurement"."buyer_quote_acceptances" ADD CONSTRAINT "buyer_quote_acceptances_request_hash_check" CHECK (((request_hash IS NULL) = (buyer_id IS NULL)) AND (octet_length(request_hash) = 32)), DROP COLUMN "shipped_at", ADD COLUMN "request_hash" bytea NULL;
ALTER TABLE "procurement"."request_revisions" DROP CONSTRAINT "request_revisions_destination_check", ADD CONSTRAINT "request_revisions_destination_check" CHECK (((region_code IS NULL) = (administrative_area IS NULL)) AND ((region_code IS NULL) = (locality IS NULL))), DROP COLUMN "ship_to_id";
ALTER TABLE "procurement"."turns" DROP CONSTRAINT "turns_address_check", DROP COLUMN "address_id";
DROP TABLE "procurement"."request_ship_tos";
