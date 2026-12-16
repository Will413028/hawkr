ALTER TABLE media.assets
    ADD COLUMN pdq_hash BYTEA,
    ADD COLUMN pdq_quality SMALLINT,
    ADD CONSTRAINT assets_pdq_fields_check CHECK ((pdq_hash IS NULL) = (pdq_quality IS NULL)),
    ADD CONSTRAINT assets_pdq_fingerprint_check CHECK (
        pdq_hash IS NULL OR (visibility = 'PUBLIC' AND octet_length(pdq_hash) = 32 AND pdq_quality BETWEEN 0 AND 100)
    );
