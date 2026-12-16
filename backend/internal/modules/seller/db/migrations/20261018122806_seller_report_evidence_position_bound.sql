ALTER TABLE "seller"."report_evidence" DROP CONSTRAINT "report_evidence_position_check", ADD CONSTRAINT "report_evidence_position_check" CHECK (("position" >= 0) AND ("position" < 55));
