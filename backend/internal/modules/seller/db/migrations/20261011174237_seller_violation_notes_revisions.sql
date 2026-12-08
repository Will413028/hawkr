DO $$
DECLARE
  unexplained text;
BEGIN
  SELECT string_agg(v.id::text, ', ' ORDER BY v.id) INTO unexplained
  FROM "seller"."violations" v
  WHERE v.version <> 1
    + (SELECT count(*) FROM "seller"."violation_changes" c WHERE c.violation_id = v.id)
    + CASE WHEN v.appeal_status IS NOT NULL THEN 1 ELSE 0 END
    + CASE WHEN v.appeal_status IN ('ACCEPTED', 'REJECTED') THEN 1 ELSE 0 END
    + CASE WHEN v.status = 'REVOKED' AND v.appeal_status IS DISTINCT FROM 'ACCEPTED' THEN 1 ELSE 0 END;
  IF unexplained IS NOT NULL THEN
    RAISE EXCEPTION 'violations.version 有無法由 violation_changes 解釋的加一，回填會寫出錯誤的歷史，請先人工補齊：%', unexplained;
  END IF;
END
$$;
CREATE TABLE "seller"."violation_revisions" (
  "violation_id" uuid NOT NULL,
  "revision" integer NOT NULL,
  "statement_to_seller" text NOT NULL,
  "sanction_ends_at" timestamptz NULL,
  "admin_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("violation_id", "revision"),
  CONSTRAINT "violation_revisions_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "violation_revisions_revision_check" CHECK (revision >= 1),
  CONSTRAINT "violation_revisions_statement_check" CHECK ((char_length(statement_to_seller) >= 1) AND (char_length(statement_to_seller) <= 2000))
);
CREATE TABLE "seller"."violation_notes" (
  "note_id" uuid NOT NULL,
  "violation_id" uuid NOT NULL,
  "admin_id" bigint NOT NULL,
  "body" text NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("note_id"),
  CONSTRAINT "violation_notes_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "violation_notes_body_check" CHECK ((char_length(body) >= 1) AND (char_length(body) <= 2000))
);
CREATE INDEX "violation_notes_violation" ON "seller"."violation_notes" ("violation_id", "created_at", "note_id");
ALTER TABLE "seller"."violations" ADD COLUMN "current_revision" integer NULL, ADD COLUMN "appeal_revision" integer NULL;
INSERT INTO "seller"."violation_revisions" ("violation_id", "revision", "statement_to_seller", "sanction_ends_at", "admin_id", "created_at")
WITH ranked AS (
  SELECT c.*, row_number() OVER (PARTITION BY c.violation_id ORDER BY c.version) AS n
  FROM "seller"."violation_changes" c
  WHERE c.statement_before IS NOT NULL OR c.ends_at_after IS NOT NULL
),
revisions AS (
  SELECT v.id AS violation_id, 1 AS revision, v.created_by_admin_id AS admin_id, v.created_at
  FROM "seller"."violations" v
  UNION ALL
  SELECT r.violation_id, (r.n + 1)::integer, r.admin_id, r.changed_at
  FROM ranked r
)
SELECT r.violation_id, r.revision,
  COALESCE((SELECT k.statement_before FROM ranked k
            WHERE k.violation_id = r.violation_id AND k.n >= r.revision AND k.statement_before IS NOT NULL
            ORDER BY k.n LIMIT 1), v.statement_to_seller),
  CASE WHEN v.penalty = 'SUSPENSION' THEN COALESCE((SELECT k.ends_at_before FROM ranked k
            WHERE k.violation_id = r.violation_id AND k.n >= r.revision AND k.ends_at_before IS NOT NULL
            ORDER BY k.n LIMIT 1), (SELECT s.ends_at FROM "seller"."suspensions" s WHERE s.violation_id = v.id)) END,
  r.admin_id, r.created_at
FROM revisions r
JOIN "seller"."violations" v ON v.id = r.violation_id;
INSERT INTO "seller"."violation_notes" ("note_id", "violation_id", "admin_id", "body", "created_at")
WITH described AS (
  SELECT c.violation_id, c.admin_id, c.changed_at, c.description_before,
         row_number() OVER (PARTITION BY c.violation_id ORDER BY c.version) AS k
  FROM "seller"."violation_changes" c
  WHERE c.description_before IS NOT NULL
)
SELECT uuidv7(), v.id, v.created_by_admin_id,
  COALESCE((SELECT d.description_before FROM described d WHERE d.violation_id = v.id AND d.k = 1), v.description), v.created_at
FROM "seller"."violations" v
UNION ALL
SELECT uuidv7(), d.violation_id, d.admin_id,
  COALESCE((SELECT nx.description_before FROM described nx WHERE nx.violation_id = d.violation_id AND nx.k = d.k + 1), v.description),
  d.changed_at
FROM described d
JOIN "seller"."violations" v ON v.id = d.violation_id;
UPDATE "seller"."violations" v
SET current_revision = 1 + (SELECT count(*) FROM "seller"."violation_changes" c
                            WHERE c.violation_id = v.id AND (c.statement_before IS NOT NULL OR c.ends_at_after IS NOT NULL)),
    appeal_revision = CASE WHEN v.appeal_status IS NULL THEN NULL ELSE 1 + (
      SELECT count(*) FROM "seller"."violation_changes" c
      WHERE c.violation_id = v.id AND (c.statement_before IS NOT NULL OR c.ends_at_after IS NOT NULL) AND c.version < (
        SELECT min(g) FROM generate_series(2, 1 + (SELECT COALESCE(max(x.version), 1) FROM "seller"."violation_changes" x WHERE x.violation_id = v.id)) g
        WHERE NOT EXISTS (SELECT 1 FROM "seller"."violation_changes" x WHERE x.violation_id = v.id AND x.version = g))
    )::integer END;
ALTER TABLE "seller"."violations" DROP CONSTRAINT "violations_description_check", DROP COLUMN "description", DROP CONSTRAINT "violations_statement_check", DROP COLUMN "statement_to_seller", ALTER COLUMN "current_revision" SET NOT NULL, ADD CONSTRAINT "violations_revision_check" CHECK ((current_revision >= 1) AND ((appeal_status IS NULL) = (appeal_revision IS NULL)) AND ((appeal_revision IS NULL) OR ((appeal_revision >= 1) AND (appeal_revision <= current_revision))));
ALTER TABLE "seller"."violation_revisions" ADD CONSTRAINT "violation_revisions_violation_id_fkey" FOREIGN KEY ("violation_id") REFERENCES "seller"."violations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "seller"."violation_notes" ADD CONSTRAINT "violation_notes_violation_id_fkey" FOREIGN KEY ("violation_id") REFERENCES "seller"."violations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "seller"."violations" ADD CONSTRAINT "violations_appeal_revision_fkey" FOREIGN KEY ("id", "appeal_revision") REFERENCES "seller"."violation_revisions" ("violation_id", "revision") ON UPDATE NO ACTION ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED, ADD CONSTRAINT "violations_current_revision_fkey" FOREIGN KEY ("id", "current_revision") REFERENCES "seller"."violation_revisions" ("violation_id", "revision") ON UPDATE NO ACTION ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED;
DROP TABLE "seller"."violation_changes";
