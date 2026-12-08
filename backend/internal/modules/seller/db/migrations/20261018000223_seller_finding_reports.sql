CREATE TABLE "seller"."finding_reports" (
  "violation_id" uuid NOT NULL,
  "report_id" uuid NOT NULL,
  PRIMARY KEY ("violation_id", "report_id"),
  CONSTRAINT "finding_reports_report_id_fkey" FOREIGN KEY ("report_id") REFERENCES "seller"."reports" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "finding_reports_violation_id_fkey" FOREIGN KEY ("violation_id") REFERENCES "seller"."violations" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
CREATE INDEX "finding_reports_report" ON "seller"."finding_reports" ("report_id");
INSERT INTO "seller"."finding_reports" ("violation_id", "report_id")
SELECT "id", "source_report_id" FROM "seller"."violations" WHERE "source_report_id" IS NOT NULL;
ALTER TABLE "seller"."violations" DROP COLUMN "source_report_id";
