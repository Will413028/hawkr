CREATE SCHEMA "shipping";
CREATE TABLE "shipping"."store_shipping_options" (
  "option_id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "store_id" bigint NOT NULL,
  "name" text NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("option_id"),
  CONSTRAINT "store_shipping_options_store_name_key" UNIQUE ("store_id", "name"),
  CONSTRAINT "store_shipping_options_name_check" CHECK ((char_length(name) >= 1) AND (char_length(name) <= 50)),
  CONSTRAINT "store_shipping_options_version_check" CHECK (version >= 1)
);
CREATE TABLE "shipping"."shipping_profiles" (
  "profile_id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "store_id" bigint NOT NULL,
  "name" text NOT NULL,
  "is_default" boolean NOT NULL,
  "handling_days" integer NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("profile_id"),
  CONSTRAINT "shipping_profiles_store_name_key" UNIQUE ("store_id", "name"),
  CONSTRAINT "shipping_profiles_handling_days_check" CHECK ((handling_days >= 1) AND (handling_days <= 7)),
  CONSTRAINT "shipping_profiles_name_check" CHECK ((char_length(name) >= 1) AND (char_length(name) <= 50)),
  CONSTRAINT "shipping_profiles_version_check" CHECK (version >= 1)
);
CREATE UNIQUE INDEX "shipping_profiles_default_idx" ON "shipping"."shipping_profiles" ("store_id") WHERE is_default;
CREATE TABLE "shipping"."shipping_zones" (
  "zone_id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "profile_id" bigint NOT NULL,
  "position" integer NOT NULL,
  "name" text NOT NULL,
  "is_rest_of_world" boolean NOT NULL,
  PRIMARY KEY ("zone_id"),
  CONSTRAINT "shipping_zones_position_key" UNIQUE ("profile_id", "position"),
  CONSTRAINT "shipping_zones_profile_id_fkey" FOREIGN KEY ("profile_id") REFERENCES "shipping"."shipping_profiles" ("profile_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "shipping_zones_name_check" CHECK ((char_length(name) >= 1) AND (char_length(name) <= 50))
);
CREATE UNIQUE INDEX "shipping_zones_rest_of_world_idx" ON "shipping"."shipping_zones" ("profile_id") WHERE is_rest_of_world;
CREATE TABLE "shipping"."shipping_rates" (
  "zone_id" bigint NOT NULL,
  "option_id" bigint NOT NULL,
  "kind" text NOT NULL,
  "amount" bigint NOT NULL,
  "additional_item_amount" bigint NOT NULL DEFAULT 0,
  "free_shipping_threshold" bigint NULL,
  "currency" text NOT NULL,
  "transit_days_min" integer NOT NULL,
  "transit_days_max" integer NOT NULL,
  PRIMARY KEY ("zone_id", "option_id"),
  CONSTRAINT "shipping_rates_option_id_fkey" FOREIGN KEY ("option_id") REFERENCES "shipping"."store_shipping_options" ("option_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "shipping_rates_zone_id_fkey" FOREIGN KEY ("zone_id") REFERENCES "shipping"."shipping_zones" ("zone_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "shipping_rates_amount_check" CHECK ((amount >= 0) AND (additional_item_amount >= 0)),
  CONSTRAINT "shipping_rates_currency_check" CHECK (currency = 'TWD'::text),
  CONSTRAINT "shipping_rates_flat_additional_check" CHECK ((kind = 'PER_ITEM'::text) OR (additional_item_amount = 0)),
  CONSTRAINT "shipping_rates_kind_check" CHECK (kind = ANY (ARRAY['FLAT'::text, 'PER_ITEM'::text])),
  CONSTRAINT "shipping_rates_threshold_amount_check" CHECK ((free_shipping_threshold IS NULL) OR (amount > 0)),
  CONSTRAINT "shipping_rates_threshold_check" CHECK ((free_shipping_threshold IS NULL) OR (free_shipping_threshold > 0)),
  CONSTRAINT "shipping_rates_transit_days_check" CHECK ((transit_days_min >= 1) AND (transit_days_max >= transit_days_min) AND (transit_days_max <= 90))
);
CREATE INDEX "shipping_rates_option_id_idx" ON "shipping"."shipping_rates" ("option_id");
CREATE TABLE "shipping"."shipping_zone_members" (
  "zone_id" bigint NOT NULL,
  "region_code" text NOT NULL,
  "administrative_area" text NOT NULL DEFAULT '',
  "locality" text NOT NULL DEFAULT '',
  PRIMARY KEY ("zone_id", "region_code", "administrative_area", "locality"),
  CONSTRAINT "shipping_zone_members_zone_id_fkey" FOREIGN KEY ("zone_id") REFERENCES "shipping"."shipping_zones" ("zone_id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "shipping_zone_members_locality_check" CHECK ((locality = ''::text) OR (administrative_area <> ''::text)),
  CONSTRAINT "shipping_zone_members_region_check" CHECK (region_code ~ '^[A-Z]{2}$'::text)
);
