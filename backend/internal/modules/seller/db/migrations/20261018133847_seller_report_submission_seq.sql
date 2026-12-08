ALTER TABLE "seller"."report_supplements" ADD COLUMN "seq" smallint NULL;
UPDATE "seller"."report_supplements" p SET "seq" = n.seq
FROM (SELECT id, (row_number() OVER (PARTITION BY report_id ORDER BY created_at, id))::smallint AS seq FROM "seller"."report_supplements") n
WHERE n.id = p.id;
ALTER TABLE "seller"."report_supplements" ALTER COLUMN "seq" SET NOT NULL, ADD CONSTRAINT "report_supplements_seq_check" CHECK ((seq >= 1) AND (seq <= 10)), ADD CONSTRAINT "report_supplements_report_seq_key" UNIQUE ("report_id", "seq"), ADD CONSTRAINT "report_supplements_seq_key" UNIQUE ("id", "report_id", "seq");
ALTER TABLE "seller"."reports" ADD COLUMN "supplements_seen_at" timestamptz NULL, ADD CONSTRAINT "reports_supplements_seen_check" CHECK ((supplements_seen_at IS NULL) OR (supplements_seen_at >= created_at));
CREATE INDEX "reports_contact_cap" ON "seller"."reports" ("created_at") WHERE ((reporter_buyer_id IS NULL) AND (contact_erased_at IS NULL));
ALTER TABLE "seller"."evidence_accesses" DROP CONSTRAINT "evidence_accesses_report_fkey", ADD COLUMN "submission_seq" smallint NULL;
ALTER TABLE "seller"."report_evidence" DROP CONSTRAINT "report_evidence_pkey", DROP CONSTRAINT "report_evidence_supplement_fkey", DROP CONSTRAINT "report_evidence_position_check", ADD COLUMN "submission_seq" smallint NULL, ADD COLUMN "new_position" integer NULL;
WITH numbered AS (
  SELECT e.report_id, e.position AS old_position, coalesce(p.seq, 0) AS seq,
         (row_number() OVER (PARTITION BY e.report_id, coalesce(p.seq, 0) ORDER BY e.position) - 1)::integer AS new_position
  FROM "seller"."report_evidence" e
  LEFT JOIN "seller"."report_supplements" p ON p.id = e.supplement_id
)
UPDATE "seller"."report_evidence" e SET "submission_seq" = n.seq, "new_position" = n.new_position
FROM numbered n WHERE n.report_id = e.report_id AND n.old_position = e.position;
UPDATE "seller"."evidence_accesses" a SET "submission_seq" = e.submission_seq, "position" = e.new_position
FROM "seller"."report_evidence" e WHERE a.report_id = e.report_id AND a.position = e.position;
UPDATE "seller"."report_evidence" SET "position" = "new_position";
ALTER TABLE "seller"."report_evidence" DROP COLUMN "new_position", ALTER COLUMN "submission_seq" SET NOT NULL, ADD CONSTRAINT "report_evidence_position_check" CHECK (("position" >= 0) AND ("position" <= 4)), ADD CONSTRAINT "report_evidence_submission_check" CHECK ((submission_seq >= 0) AND (submission_seq <= 10)), ADD CONSTRAINT "report_evidence_supplement_check" CHECK ((submission_seq = 0) = (supplement_id IS NULL)), ADD PRIMARY KEY ("report_id", "submission_seq", "position"), ADD CONSTRAINT "report_evidence_supplement_fkey" FOREIGN KEY ("supplement_id", "report_id", "submission_seq") REFERENCES "seller"."report_supplements" ("id", "report_id", "seq") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "seller"."evidence_accesses" ADD CONSTRAINT "evidence_accesses_seq_check" CHECK ((report_id IS NULL) = (submission_seq IS NULL)), ADD CONSTRAINT "evidence_accesses_report_fkey" FOREIGN KEY ("report_id", "submission_seq", "position") REFERENCES "seller"."report_evidence" ("report_id", "submission_seq", "position") ON UPDATE NO ACTION ON DELETE NO ACTION;
