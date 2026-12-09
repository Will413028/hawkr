CREATE TABLE "catalog"."product_collections" (
  "id" uuid NOT NULL,
  "kind" text NOT NULL,
  "name" text NOT NULL,
  "category_ids" uuid[] NOT NULL DEFAULT '{}',
  "price_min" bigint NULL,
  "price_max" bigint NULL,
  "hashtags" text[] NOT NULL DEFAULT '{}',
  "hashtag_all" boolean NOT NULL DEFAULT false,
  "store_ids" bigint[] NOT NULL DEFAULT '{}',
  "on_sale" boolean NOT NULL DEFAULT false,
  "sort" text NULL,
  "version" bigint NOT NULL DEFAULT 1,
  "created_at" timestamptz NOT NULL,
  "updated_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "product_collections_kind_check" CHECK (kind = ANY (ARRAY['RULE'::text, 'MANUAL'::text])),
  CONSTRAINT "product_collections_name_check" CHECK ((char_length(name) >= 1) AND (char_length(name) <= 100)),
  CONSTRAINT "product_collections_price_check" CHECK (((price_min IS NULL) OR (price_min >= 0)) AND ((price_max IS NULL) OR (price_max >= 0)) AND ((price_min IS NULL) OR (price_max IS NULL) OR (price_min <= price_max))),
  CONSTRAINT "product_collections_rule_check" CHECK (((kind = 'RULE'::text) AND (sort = ANY (ARRAY['LATEST'::text, 'PRICE_ASC'::text, 'PRICE_DESC'::text, 'SALES'::text, 'RATING'::text]))) OR ((kind = 'MANUAL'::text) AND (sort IS NULL) AND (cardinality(category_ids) = 0) AND (price_min IS NULL) AND (price_max IS NULL) AND (cardinality(hashtags) = 0) AND (NOT hashtag_all) AND (cardinality(store_ids) = 0) AND (NOT on_sale))),
  CONSTRAINT "product_collections_version_check" CHECK (version >= 1)
);
CREATE TABLE "catalog"."product_collection_items" (
  "collection_id" uuid NOT NULL,
  "product_id" uuid NOT NULL,
  "position" integer NOT NULL,
  PRIMARY KEY ("collection_id", "product_id"),
  CONSTRAINT "product_collection_items_position_key" UNIQUE ("collection_id", "position"),
  CONSTRAINT "product_collection_items_collection_id_fkey" FOREIGN KEY ("collection_id") REFERENCES "catalog"."product_collections" ("id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "product_collection_items_product_id_fkey" FOREIGN KEY ("product_id") REFERENCES "catalog"."products" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "product_collection_items_position_check" CHECK ("position" >= 0)
);
CREATE INDEX "product_collection_items_product_idx" ON "catalog"."product_collection_items" ("product_id");
