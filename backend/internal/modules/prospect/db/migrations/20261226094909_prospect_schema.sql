CREATE SCHEMA "prospect";
CREATE TABLE "prospect"."prospects" (
  "prospect_id" bigint NOT NULL GENERATED ALWAYS AS IDENTITY,
  "version" bigint NOT NULL DEFAULT 1,
  "display_name" text NOT NULL,
  "vendor_type" text NOT NULL,
  "status" text NOT NULL DEFAULT 'ACTIVE',
  "outreach_status" text NOT NULL DEFAULT 'NOT_CONTACTED',
  "live" boolean NULL GENERATED ALWAYS AS (status <> 'ARCHIVED'::text) STORED,
  "tax_id" text NULL,
  "converted_store_id" bigint NULL,
  "converted_at" timestamptz NULL,
  "merged_into" bigint NULL,
  "category" text NULL,
  "region" text NULL,
  "product_summary" text NULL,
  "positioning" text NULL,
  "research_summary" text NULL,
  "priority_letter" text NULL,
  "priority_stars" integer NOT NULL DEFAULT 0,
  "logo_key" text NULL,
  "logo_asset_id" uuid NULL,
  "logo_source_url" text NULL,
  "cover_key" text NULL,
  "cover_asset_id" uuid NULL,
  "cover_source_url" text NULL,
  "created_by_admin_id" bigint NULL,
  "updated_by_admin_id" bigint NULL,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("prospect_id"),
  CONSTRAINT "prospects_merged_into_fkey" FOREIGN KEY ("merged_into") REFERENCES "prospect"."prospects" ("prospect_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "prospects_admin_check" CHECK ((created_by_admin_id > 0) AND (updated_by_admin_id > 0)),
  CONSTRAINT "prospects_converted_check" CHECK (((status = 'CONVERTED'::text) = (converted_store_id IS NOT NULL)) AND ((converted_store_id IS NULL) = (converted_at IS NULL)) AND ((status = 'CONVERTED'::text) = (outreach_status = 'CONVERTED'::text))),
  CONSTRAINT "prospects_display_name_check" CHECK ((char_length(display_name) >= 1) AND (char_length(display_name) <= 255) AND (display_name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "prospects_images_check" CHECK (((logo_key IS NULL) = (logo_asset_id IS NULL)) AND ((cover_key IS NULL) = (cover_asset_id IS NULL)) AND ((status <> 'ARCHIVED'::text) OR ((logo_key IS NULL) AND (cover_key IS NULL)))),
  CONSTRAINT "prospects_merged_check" CHECK ((merged_into IS NULL) OR ((status = 'ARCHIVED'::text) AND (merged_into <> prospect_id))),
  CONSTRAINT "prospects_outreach_check" CHECK (outreach_status = ANY (ARRAY['NOT_CONTACTED'::text, 'INVITED'::text, 'REPLIED'::text, 'DECLINED'::text, 'DO_NOT_CONTACT'::text, 'CONVERTED'::text])),
  CONSTRAINT "prospects_priority_check" CHECK ((priority_stars >= 0) AND (char_length(priority_letter) >= 1) AND (char_length(priority_letter) <= 4)),
  CONSTRAINT "prospects_source_urls_check" CHECK (((logo_key IS NOT NULL) OR (logo_source_url IS NULL)) AND ((cover_key IS NOT NULL) OR (cover_source_url IS NULL))),
  CONSTRAINT "prospects_status_check" CHECK (status = ANY (ARRAY['ACTIVE'::text, 'ARCHIVED'::text, 'CONVERTED'::text])),
  CONSTRAINT "prospects_tax_id_check" CHECK (tax_id ~ '^[0-9]{8}$'::text),
  CONSTRAINT "prospects_text_check" CHECK ((char_length(category) >= 1) AND (char_length(category) <= 100) AND (char_length(region) >= 1) AND (char_length(region) <= 100) AND (char_length(product_summary) >= 1) AND (char_length(positioning) >= 1) AND (char_length(research_summary) >= 1)),
  CONSTRAINT "prospects_vendor_type_check" CHECK (vendor_type = ANY (ARRAY['INDIVIDUAL'::text, 'BUSINESS'::text])),
  CONSTRAINT "prospects_version_check" CHECK (version >= 1)
);
CREATE INDEX "prospects_active_name" ON "prospect"."prospects" ((lower(display_name)), "prospect_id") WHERE (status = 'ACTIVE'::text);
CREATE UNIQUE INDEX "prospects_converted_store" ON "prospect"."prospects" ("converted_store_id") WHERE (converted_store_id IS NOT NULL);
CREATE INDEX "prospects_list" ON "prospect"."prospects" ("updated_at" DESC, "prospect_id" DESC);
CREATE INDEX "prospects_merged_into" ON "prospect"."prospects" ("merged_into") WHERE (merged_into IS NOT NULL);
CREATE UNIQUE INDEX "prospects_tax_id" ON "prospect"."prospects" ("tax_id") WHERE ((tax_id IS NOT NULL) AND live);
CREATE TABLE "prospect"."prospect_categories" (
  "prospect_id" bigint NOT NULL,
  "category_id" text NOT NULL,
  PRIMARY KEY ("prospect_id", "category_id"),
  CONSTRAINT "prospect_categories_prospect_id_fkey" FOREIGN KEY ("prospect_id") REFERENCES "prospect"."prospects" ("prospect_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "prospect_categories_category_check" CHECK ((char_length(category_id) >= 1) AND (char_length(category_id) <= 64))
);
CREATE TABLE "prospect"."prospect_contacts" (
  "prospect_id" bigint NOT NULL,
  "kind" text NOT NULL,
  "value" text NOT NULL,
  "match_key" text NULL,
  "is_primary" boolean NOT NULL,
  "primary_marker" boolean NULL GENERATED ALWAYS AS (
CASE
    WHEN is_primary THEN true
    ELSE NULL::boolean
END) STORED,
  "has_contact" boolean NULL GENERATED ALWAYS AS (true) STORED,
  PRIMARY KEY ("prospect_id", "kind", "value"),
  CONSTRAINT "prospect_contacts_primary" UNIQUE ("prospect_id", "kind", "primary_marker"),
  CONSTRAINT "prospect_contacts_has_primary" FOREIGN KEY ("prospect_id", "kind", "has_contact") REFERENCES "prospect"."prospect_contacts" ("prospect_id", "kind", "primary_marker") ON UPDATE NO ACTION ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
  CONSTRAINT "prospect_contacts_prospect_id_fkey" FOREIGN KEY ("prospect_id") REFERENCES "prospect"."prospects" ("prospect_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "prospect_contacts_kind_check" CHECK (kind = ANY (ARRAY['EMAIL'::text, 'PHONE'::text, 'WEBSITE'::text, 'SOCIAL'::text])),
  CONSTRAINT "prospect_contacts_match_key_check" CHECK ((match_key IS NULL) OR ((char_length(match_key) <= 600) AND
CASE kind
    WHEN 'EMAIL'::text THEN (match_key ~ '^EMAIL:.+$'::text)
    WHEN 'PHONE'::text THEN (match_key ~ '^PHONE:.+$'::text)
    WHEN 'WEBSITE'::text THEN (match_key ~ '^(DOMAIN|SOCIAL):.+$'::text)
    ELSE (match_key ~ '^SOCIAL:.+$'::text)
END)),
  CONSTRAINT "prospect_contacts_value_check" CHECK ((char_length(value) >= 1) AND (value !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text) AND (char_length(value) <=
CASE kind
    WHEN 'EMAIL'::text THEN 255
    WHEN 'PHONE'::text THEN 50
    ELSE 500
END))
);
CREATE INDEX "prospect_contacts_match_key" ON "prospect"."prospect_contacts" ("match_key", "prospect_id") WHERE (match_key IS NOT NULL);
CREATE TABLE "prospect"."prospect_distinct_pairs" (
  "low_prospect_id" bigint NOT NULL,
  "high_prospect_id" bigint NOT NULL,
  "confirmed_by_admin_id" bigint NOT NULL,
  "confirmed_at" timestamptz NOT NULL,
  PRIMARY KEY ("low_prospect_id", "high_prospect_id"),
  CONSTRAINT "prospect_distinct_pairs_high_prospect_id_fkey" FOREIGN KEY ("high_prospect_id") REFERENCES "prospect"."prospects" ("prospect_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "prospect_distinct_pairs_low_prospect_id_fkey" FOREIGN KEY ("low_prospect_id") REFERENCES "prospect"."prospects" ("prospect_id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "prospect_distinct_pairs_admin_check" CHECK (confirmed_by_admin_id > 0),
  CONSTRAINT "prospect_distinct_pairs_order_check" CHECK (low_prospect_id < high_prospect_id)
);
CREATE INDEX "prospect_distinct_pairs_high" ON "prospect"."prospect_distinct_pairs" ("high_prospect_id");
