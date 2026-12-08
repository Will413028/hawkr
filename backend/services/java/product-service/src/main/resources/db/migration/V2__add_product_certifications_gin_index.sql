CREATE INDEX IF NOT EXISTS idx_product_certifications_gin
    ON product USING gin (certifications jsonb_path_ops);
