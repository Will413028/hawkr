DELETE FROM "ordering"."after_sale_evidence" WHERE "return_request_id" IN (SELECT "id" FROM "ordering"."return_requests" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE')) OR "not_received_report_id" IN (SELECT "id" FROM "ordering"."not_received_reports" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE'));
DELETE FROM "ordering"."return_requests" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."not_received_reports" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."cancellations" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."shipments" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE';
