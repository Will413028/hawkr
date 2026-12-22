DELETE FROM "ordering"."after_sale_evidence" WHERE "return_request_id" IN (SELECT "id" FROM "ordering"."return_requests" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE')) OR "not_received_report_id" IN (SELECT "id" FROM "ordering"."not_received_reports" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE'));
DELETE FROM "ordering"."return_requests" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."not_received_reports" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."cancellations" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."shipments" WHERE "order_id" IN (SELECT "id" FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE');
DELETE FROM "ordering"."orders" WHERE "source_kind" = 'QUOTE';
ALTER TABLE "ordering"."order_items" DROP CONSTRAINT "order_items_unit_check", DROP CONSTRAINT "order_items_quantity_check", ADD CONSTRAINT "order_items_quantity_check" CHECK (quantity > 0), ADD CONSTRAINT "order_items_unit_check" CHECK (unit = ANY (ARRAY['PIECE'::text, 'SET'::text, 'BOX'::text, 'PACK'::text, 'PAIR'::text, 'KILOGRAM'::text, 'METER'::text])), ALTER COLUMN "quantity" TYPE integer;
