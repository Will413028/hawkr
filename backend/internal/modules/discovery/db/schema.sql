
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA discovery;

CREATE TABLE discovery.seller_scores (
    store_id                UUID PRIMARY KEY,
    score                   DOUBLE PRECISION NOT NULL,
    demand                  DOUBLE PRECISION NOT NULL,
    quality                 DOUBLE PRECISION NOT NULL,
    reliability_penalty     DOUBLE PRECISION NOT NULL,
    newness                 DOUBLE PRECISION NOT NULL,
    distinct_buyers         BIGINT NOT NULL,
    qualifying_orders       BIGINT NOT NULL,
    seller_cancelled_orders BIGINT NOT NULL,
    rating_count            BIGINT NOT NULL,
    rating_average          DOUBLE PRECISION,
    published_at            TIMESTAMPTZ NOT NULL,
    formula_version         INTEGER NOT NULL,
    computed_at             TIMESTAMPTZ NOT NULL,
    CONSTRAINT seller_scores_score_check CHECK (score > '-Infinity'::double precision AND score < 'Infinity'::double precision),
    CONSTRAINT seller_scores_demand_check CHECK (demand >= 0 AND demand <= 1),
    CONSTRAINT seller_scores_quality_check CHECK (quality >= 0 AND quality <= 1),
    CONSTRAINT seller_scores_penalty_check CHECK (reliability_penalty >= 0 AND reliability_penalty <= 1),
    CONSTRAINT seller_scores_newness_check CHECK (newness >= 0 AND newness <= 1),
    CONSTRAINT seller_scores_counts_check CHECK (
        distinct_buyers >= 0 AND qualifying_orders >= 0 AND seller_cancelled_orders >= 0 AND rating_count >= 0
    ),
    CONSTRAINT seller_scores_rating_check CHECK (
        (rating_count = 0 AND rating_average IS NULL) OR (rating_count > 0 AND (rating_average >= 0 AND rating_average <= 5))
    ),
    CONSTRAINT seller_scores_version_check CHECK (formula_version >= 1),
    CONSTRAINT seller_scores_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id]))
);

CREATE INDEX seller_scores_rank_idx ON discovery.seller_scores (score DESC, published_at DESC, store_id DESC);

CREATE TABLE discovery.home_layout_state (
    singleton BOOLEAN PRIMARY KEY DEFAULT true,
    version   BIGINT NOT NULL,
    CONSTRAINT home_layout_state_singleton_check CHECK (singleton),
    CONSTRAINT home_layout_state_version_check CHECK (version >= 1)
);

CREATE TABLE discovery.home_blocks (
    position     INTEGER PRIMARY KEY,
    kind         TEXT NOT NULL,
    collection_id UUID,
    title        JSONB NOT NULL,
    intro        JSONB NOT NULL,
    CONSTRAINT home_blocks_position_check CHECK (position >= 1 AND position <= 20),
    CONSTRAINT home_blocks_kind_check CHECK (kind IN ('COLLECTION', 'RECOMMENDED_SELLERS', 'POSTS')),
    CONSTRAINT home_blocks_collection_id_check CHECK (
        (kind = 'COLLECTION' AND collection_id IS NOT NULL) OR
        (kind <> 'COLLECTION' AND collection_id IS NULL)
    ),
    CONSTRAINT home_blocks_title_check CHECK (
        jsonb_typeof(title) = 'object'
        AND COALESCE(jsonb_typeof(title -> 'zh-TW'), '') = 'string'
        AND (char_length(title ->> 'zh-TW') >= 1 AND char_length(title ->> 'zh-TW') <= 100)
        AND COALESCE(jsonb_typeof(title -> 'en'), '') = 'string'
        AND (char_length(title ->> 'en') >= 1 AND char_length(title ->> 'en') <= 100)
    ),
    CONSTRAINT home_blocks_intro_check CHECK (
        jsonb_typeof(intro) = 'object'
        AND COALESCE(jsonb_typeof(intro -> 'zh-TW'), '') = 'string'
        AND (char_length(intro ->> 'zh-TW') >= 0 AND char_length(intro ->> 'zh-TW') <= 100)
        AND COALESCE(jsonb_typeof(intro -> 'en'), '') = 'string'
        AND (char_length(intro ->> 'en') >= 0 AND char_length(intro ->> 'en') <= 100)
    )
);

CREATE TABLE discovery.recompute_state (
    job                       TEXT PRIMARY KEY,
    last_attempt_started_at   TIMESTAMPTZ NOT NULL,
    last_succeeded_started_at TIMESTAMPTZ,
    last_succeeded_at         TIMESTAMPTZ,
    last_failed_at            TIMESTAMPTZ,
    last_error                TEXT,
    CONSTRAINT recompute_state_job_check CHECK (job ~ '^[a-z][a-z_]{0,39}$'),
    CONSTRAINT recompute_state_success_check CHECK (
        (last_succeeded_started_at IS NULL AND last_succeeded_at IS NULL) OR
        (last_succeeded_started_at IS NOT NULL AND last_succeeded_at >= last_succeeded_started_at AND
         last_succeeded_started_at <= last_attempt_started_at)
    ),
    CONSTRAINT recompute_state_failure_check CHECK (
        (last_failed_at IS NULL AND last_error IS NULL) OR
        (last_failed_at IS NOT NULL AND last_error IS NOT NULL AND (char_length(last_error) >= 1 AND char_length(last_error) <= 500))
    )
);
