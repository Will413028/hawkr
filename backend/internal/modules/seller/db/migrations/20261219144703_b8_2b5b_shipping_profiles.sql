CREATE TABLE "seller"."shipping_profiles" (
  "profile_id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "store_id" bigint NOT NULL,
  "name" text NOT NULL,
  "is_default" boolean NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("profile_id"),
  CONSTRAINT "shipping_profiles_store_name_key" UNIQUE ("store_id", "name"),
  CONSTRAINT "shipping_profiles_store_id_fkey" FOREIGN KEY ("store_id") REFERENCES "seller"."stores" ("store_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "shipping_profiles_name_check" CHECK ((char_length(name) >= 1) AND (char_length(name) <= 50)),
  CONSTRAINT "shipping_profiles_version_check" CHECK (version >= 1)
);
CREATE UNIQUE INDEX "shipping_profiles_default_idx" ON "seller"."shipping_profiles" ("store_id") WHERE is_default;
CREATE TABLE "seller"."shipping_zones" (
  "zone_id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "profile_id" bigint NOT NULL,
  "position" integer NOT NULL,
  "name" text NOT NULL,
  "is_rest_of_world" boolean NOT NULL,
  "handling_days" integer NOT NULL,
  "transit_days_min" integer NOT NULL,
  "transit_days_max" integer NOT NULL,
  PRIMARY KEY ("zone_id"),
  CONSTRAINT "shipping_zones_position_key" UNIQUE ("profile_id", "position"),
  CONSTRAINT "shipping_zones_profile_id_fkey" FOREIGN KEY ("profile_id") REFERENCES "seller"."shipping_profiles" ("profile_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "shipping_zones_handling_days_check" CHECK ((handling_days >= 1) AND (handling_days <= 7)),
  CONSTRAINT "shipping_zones_name_check" CHECK ((char_length(name) >= 1) AND (char_length(name) <= 50)),
  CONSTRAINT "shipping_zones_transit_days_check" CHECK ((transit_days_min >= 1) AND (transit_days_max >= transit_days_min) AND (transit_days_max <= 90))
);
CREATE UNIQUE INDEX "shipping_zones_rest_of_world_idx" ON "seller"."shipping_zones" ("profile_id") WHERE is_rest_of_world;
CREATE TABLE "seller"."shipping_rates" (
  "zone_id" bigint NOT NULL,
  "kind" text NOT NULL,
  "amount" bigint NOT NULL,
  "additional_item_amount" bigint NOT NULL DEFAULT 0,
  "free_shipping_threshold" bigint NULL,
  "currency" text NOT NULL,
  PRIMARY KEY ("zone_id"),
  CONSTRAINT "shipping_rates_zone_id_fkey" FOREIGN KEY ("zone_id") REFERENCES "seller"."shipping_zones" ("zone_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "shipping_rates_amount_check" CHECK ((amount >= 0) AND (additional_item_amount >= 0)),
  CONSTRAINT "shipping_rates_currency_check" CHECK (currency = 'TWD'::text),
  CONSTRAINT "shipping_rates_flat_additional_check" CHECK ((kind = 'PER_ITEM'::text) OR (additional_item_amount = 0)),
  CONSTRAINT "shipping_rates_kind_check" CHECK (kind = ANY (ARRAY['FLAT'::text, 'PER_ITEM'::text])),
  CONSTRAINT "shipping_rates_threshold_amount_check" CHECK ((free_shipping_threshold IS NULL) OR (amount > 0)),
  CONSTRAINT "shipping_rates_threshold_check" CHECK ((free_shipping_threshold IS NULL) OR (free_shipping_threshold > 0))
);
CREATE TABLE "seller"."shipping_zone_members" (
  "zone_id" bigint NOT NULL,
  "region_code" text NOT NULL,
  "administrative_area" text NOT NULL DEFAULT '',
  "locality" text NOT NULL DEFAULT '',
  PRIMARY KEY ("zone_id", "region_code", "administrative_area", "locality"),
  CONSTRAINT "shipping_zone_members_zone_id_fkey" FOREIGN KEY ("zone_id") REFERENCES "seller"."shipping_zones" ("zone_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "shipping_zone_members_locality_check" CHECK ((locality = ''::text) OR (administrative_area <> ''::text)),
  CONSTRAINT "shipping_zone_members_region_check" CHECK (region_code ~ '^[A-Z]{2}$'::text)
);
DROP TABLE "seller"."shipping_fee_settings";
