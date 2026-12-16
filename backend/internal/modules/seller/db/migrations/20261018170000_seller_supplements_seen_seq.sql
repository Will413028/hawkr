ALTER TABLE "seller"."reports" ADD COLUMN "supplements_seen_seq" smallint NOT NULL DEFAULT 0;
UPDATE "seller"."reports" r SET "supplements_seen_seq" = n.seq
FROM (SELECT p.report_id, max(p.seq) AS seq FROM "seller"."report_supplements" p
      JOIN "seller"."reports" r2 ON r2.id = p.report_id
      WHERE r2.supplements_seen_at IS NOT NULL AND p.created_at <= r2.supplements_seen_at
      GROUP BY p.report_id) n
WHERE n.report_id = r.id;
ALTER TABLE "seller"."reports" DROP CONSTRAINT "reports_supplements_seen_check", DROP COLUMN "supplements_seen_at", ADD CONSTRAINT "reports_supplements_seen_check" CHECK ((supplements_seen_seq >= 0) AND (supplements_seen_seq <= 10));
