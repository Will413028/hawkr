-- Create "shipping_fee_settings" table
CREATE TABLE "seller"."shipping_fee_settings" (
  "store_id" bigint NOT NULL,
  "flat_fee" bigint NOT NULL,
  "free_shipping_threshold" bigint NULL,
  "handling_days" integer NOT NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("store_id"),
  CONSTRAINT "shipping_fee_settings_store_id_fkey" FOREIGN KEY ("store_id") REFERENCES "seller"."stores" ("store_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "shipping_fee_settings_flat_fee_check" CHECK (flat_fee >= 0),
  CONSTRAINT "shipping_fee_settings_handling_days_check" CHECK ((handling_days >= 1) AND (handling_days <= 7)),
  CONSTRAINT "shipping_fee_settings_threshold_check" CHECK ((free_shipping_threshold IS NULL) OR (free_shipping_threshold > 0)),
  CONSTRAINT "shipping_fee_settings_threshold_fee_check" CHECK ((free_shipping_threshold IS NULL) OR (flat_fee > 0)),
  CONSTRAINT "shipping_fee_settings_version_check" CHECK (version >= 1)
);
