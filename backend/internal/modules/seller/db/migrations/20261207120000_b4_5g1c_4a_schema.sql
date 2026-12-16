ALTER TABLE seller.match_reviews ADD COLUMN evidence_owner_kind TEXT, ADD COLUMN evidence_snapshot_id UUID, ADD CONSTRAINT match_reviews_evidence_ref_check CHECK (
    (evidence_owner_kind IS NULL) = (evidence_snapshot_id IS NULL)
    AND (
        evidence_owner_kind IS NULL
        OR (content_kind = 'POST' AND evidence_owner_kind = 'SOCIAL')
        OR (content_kind = 'PRODUCT' AND evidence_owner_kind = 'CATALOG')
    )
);
DROP INDEX seller.match_reviews_open_content;
CREATE UNIQUE INDEX match_reviews_open_content ON seller.match_reviews (content_kind, content_id) WHERE status = 'OPEN';
