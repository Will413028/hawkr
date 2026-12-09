CREATE TABLE "discovery"."home_blocks" (
  "position" integer NOT NULL,
  "kind" text NOT NULL,
  "collection_id" uuid NULL,
  "title" jsonb NOT NULL,
  "intro" jsonb NOT NULL,
  PRIMARY KEY ("position"),
  CONSTRAINT "home_blocks_collection_id_check" CHECK (((kind = 'COLLECTION'::text) AND (collection_id IS NOT NULL)) OR ((kind <> 'COLLECTION'::text) AND (collection_id IS NULL))),
  CONSTRAINT "home_blocks_intro_check" CHECK ((jsonb_typeof(intro) = 'object'::text) AND (COALESCE(jsonb_typeof((intro -> 'zh-TW'::text)), ''::text) = 'string'::text) AND ((char_length((intro ->> 'zh-TW'::text)) >= 0) AND (char_length((intro ->> 'zh-TW'::text)) <= 100)) AND (COALESCE(jsonb_typeof((intro -> 'en'::text)), ''::text) = 'string'::text) AND ((char_length((intro ->> 'en'::text)) >= 0) AND (char_length((intro ->> 'en'::text)) <= 100))),
  CONSTRAINT "home_blocks_kind_check" CHECK (kind = ANY (ARRAY['COLLECTION'::text, 'RECOMMENDED_SELLERS'::text, 'POSTS'::text])),
  CONSTRAINT "home_blocks_position_check" CHECK (("position" >= 1) AND ("position" <= 20)),
  CONSTRAINT "home_blocks_title_check" CHECK ((jsonb_typeof(title) = 'object'::text) AND (COALESCE(jsonb_typeof((title -> 'zh-TW'::text)), ''::text) = 'string'::text) AND ((char_length((title ->> 'zh-TW'::text)) >= 1) AND (char_length((title ->> 'zh-TW'::text)) <= 100)) AND (COALESCE(jsonb_typeof((title -> 'en'::text)), ''::text) = 'string'::text) AND ((char_length((title ->> 'en'::text)) >= 1) AND (char_length((title ->> 'en'::text)) <= 100)))
);
CREATE TABLE "discovery"."home_layout_state" (
  "singleton" boolean NOT NULL DEFAULT true,
  "version" bigint NOT NULL,
  PRIMARY KEY ("singleton"),
  CONSTRAINT "home_layout_state_singleton_check" CHECK (singleton),
  CONSTRAINT "home_layout_state_version_check" CHECK (version >= 1)
);
