DELETE FROM "procurement"."turns" WHERE "command_slot" = 'DELIVERY_CITY';
ALTER TABLE "procurement"."turns" DROP CONSTRAINT "turns_command_slot_check", ADD CONSTRAINT "turns_command_slot_check" CHECK (((command_slot IS NOT NULL) AND (command_slot = ANY (ARRAY['ITEM'::text, 'QUANTITY'::text, 'PACKAGING'::text, 'BUDGET_PER_UNIT'::text, 'DELIVERY_ADDRESS'::text, 'DELIVERY_DATE'::text])) AND (source = ANY (ARRAY['ANSWER'::text, 'REWIND'::text]))) OR ((command_slot IS NULL) AND (source = ANY (ARRAY['LLM_EXTRACT'::text, 'ANSWER'::text])))), ADD CONSTRAINT "turns_address_check" CHECK (((address_id IS NOT NULL) = ((NOT (command_slot IS DISTINCT FROM 'DELIVERY_ADDRESS'::text)) AND (source = 'ANSWER'::text))) AND ((address_id IS NULL) OR (address_id > 0))), ADD COLUMN "address_id" bigint NULL;
CREATE TABLE "procurement"."request_ship_tos" (
  "id" uuid NOT NULL,
  "request_id" uuid NOT NULL,
  "receiver_name" text NULL,
  "receiver_phone" text NULL,
  "postal_code" text NULL,
  "address_line1" text NULL,
  "address_line2" text NULL,
  "created_at" timestamptz NOT NULL,
  "erased_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "request_ship_tos_request_id_fkey" FOREIGN KEY ("request_id") REFERENCES "procurement"."requests" ("id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "request_ship_tos_address_line1_check" CHECK ((char_length(address_line1) >= 1) AND (char_length(address_line1) <= 255)),
  CONSTRAINT "request_ship_tos_address_line2_check" CHECK ((address_line2 IS NULL) OR ((char_length(address_line2) >= 1) AND (char_length(address_line2) <= 255))),
  CONSTRAINT "request_ship_tos_erasure_check" CHECK (((erased_at IS NULL) AND (receiver_name IS NOT NULL) AND (receiver_phone IS NOT NULL) AND (postal_code IS NOT NULL) AND (address_line1 IS NOT NULL)) OR ((erased_at IS NOT NULL) AND (receiver_name IS NULL) AND (receiver_phone IS NULL) AND (postal_code IS NULL) AND (address_line1 IS NULL) AND (address_line2 IS NULL))),
  CONSTRAINT "request_ship_tos_receiver_name_check" CHECK ((char_length(receiver_name) >= 1) AND (char_length(receiver_name) <= 100) AND (receiver_name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "request_ship_tos_receiver_phone_check" CHECK ((char_length(receiver_phone) >= 1) AND (char_length(receiver_phone) <= 50) AND (receiver_phone !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text))
);
CREATE INDEX "request_ship_tos_request" ON "procurement"."request_ship_tos" ("request_id");
ALTER TABLE "procurement"."request_revisions" DROP CONSTRAINT "request_revisions_delivery_city_check", ADD CONSTRAINT "request_revisions_destination_check" CHECK (((region_code IS NULL) = (ship_to_id IS NULL)) AND ((administrative_area IS NULL) = (ship_to_id IS NULL)) AND ((locality IS NULL) = (ship_to_id IS NULL))), ADD CONSTRAINT "request_revisions_region_code_check" CHECK (region_code ~ '^[A-Z]{2}$'::text), ADD CONSTRAINT "request_revisions_tw_address_check" CHECK ((region_code <> 'TW'::text) OR ((administrative_area ~ '^[0-9]{5}$'::text) AND (locality ~ '^[0-9]{8}$'::text) AND ("left"(locality, 5) = administrative_area))), DROP COLUMN "delivery_city", ADD COLUMN "region_code" text NULL, ADD COLUMN "administrative_area" text NULL, ADD COLUMN "locality" text NULL, ADD COLUMN "ship_to_id" uuid NULL, ADD CONSTRAINT "request_revisions_ship_to_id_fkey" FOREIGN KEY ("ship_to_id") REFERENCES "procurement"."request_ship_tos" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
