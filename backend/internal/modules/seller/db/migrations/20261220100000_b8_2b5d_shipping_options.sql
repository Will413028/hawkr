CREATE TABLE "seller"."store_shipping_options" (
  "option_id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "store_id" bigint NOT NULL,
  "name" text NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("option_id"),
  CONSTRAINT "store_shipping_options_store_name_key" UNIQUE ("store_id", "name"),
  CONSTRAINT "store_shipping_options_store_id_fkey" FOREIGN KEY ("store_id") REFERENCES "seller"."stores" ("store_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "store_shipping_options_name_check" CHECK ((char_length(name) >= 1) AND (char_length(name) <= 50)),
  CONSTRAINT "store_shipping_options_version_check" CHECK (version >= 1)
);
INSERT INTO "seller"."store_shipping_options" ("store_id", "name", "created_at", "updated_at") SELECT "store_id", '標準運費', now(), now() FROM "seller"."stores";
ALTER TABLE "seller"."shipping_profiles" ADD COLUMN "handling_days" integer NULL;
UPDATE "seller"."shipping_profiles" AS p SET "handling_days" = COALESCE((SELECT max(z."handling_days") FROM "seller"."shipping_zones" AS z WHERE z."profile_id" = p."profile_id"), 3);
ALTER TABLE "seller"."shipping_profiles" ALTER COLUMN "handling_days" SET NOT NULL, ADD CONSTRAINT "shipping_profiles_handling_days_check" CHECK ((handling_days >= 1) AND (handling_days <= 7));
ALTER TABLE "seller"."shipping_rates" ADD COLUMN "option_id" bigint NULL, ADD COLUMN "transit_days_min" integer NULL, ADD COLUMN "transit_days_max" integer NULL;
UPDATE "seller"."shipping_rates" AS r SET "option_id" = o."option_id", "transit_days_min" = z."transit_days_min", "transit_days_max" = z."transit_days_max" FROM "seller"."shipping_zones" AS z JOIN "seller"."shipping_profiles" AS p ON p."profile_id" = z."profile_id" JOIN "seller"."store_shipping_options" AS o ON o."store_id" = p."store_id" WHERE z."zone_id" = r."zone_id";
ALTER TABLE "seller"."shipping_rates" DROP CONSTRAINT "shipping_rates_pkey", ALTER COLUMN "option_id" SET NOT NULL, ALTER COLUMN "transit_days_min" SET NOT NULL, ALTER COLUMN "transit_days_max" SET NOT NULL, ADD PRIMARY KEY ("zone_id", "option_id"), ADD CONSTRAINT "shipping_rates_option_id_fkey" FOREIGN KEY ("option_id") REFERENCES "seller"."store_shipping_options" ("option_id") ON UPDATE NO ACTION ON DELETE CASCADE, ADD CONSTRAINT "shipping_rates_transit_days_check" CHECK ((transit_days_min >= 1) AND (transit_days_max >= transit_days_min) AND (transit_days_max <= 90));
ALTER TABLE "seller"."shipping_zones" DROP CONSTRAINT "shipping_zones_handling_days_check", DROP CONSTRAINT "shipping_zones_transit_days_check", DROP COLUMN "handling_days", DROP COLUMN "transit_days_min", DROP COLUMN "transit_days_max";
