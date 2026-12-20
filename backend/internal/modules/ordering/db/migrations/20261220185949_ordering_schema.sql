CREATE SCHEMA "ordering";
CREATE TABLE "ordering"."checkouts" (
  "id" uuid NOT NULL,
  "buyer_id" bigint NOT NULL,
  "idempotency_key" text NOT NULL,
  "request_hash" bytea NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "checkouts_buyer_idempotency_key" UNIQUE ("buyer_id", "idempotency_key"),
  CONSTRAINT "checkouts_buyer_check" CHECK (buyer_id > 0),
  CONSTRAINT "checkouts_idempotency_key_check" CHECK ((char_length(idempotency_key) >= 1) AND (char_length(idempotency_key) <= 128)),
  CONSTRAINT "checkouts_request_hash_check" CHECK (octet_length(request_hash) = 32)
);
CREATE TABLE "ordering"."orders" (
  "id" uuid NOT NULL,
  "source_kind" text NOT NULL,
  "checkout_id" uuid NULL,
  "quote_acceptance_id" uuid NULL,
  "order_no" text NOT NULL,
  "buyer_id" bigint NOT NULL,
  "store_id" bigint NOT NULL,
  "status" text NOT NULL,
  "currency" text NOT NULL,
  "items_subtotal" bigint NOT NULL,
  "shipping_fee" bigint NOT NULL,
  "discount_amount" bigint NOT NULL,
  "payable_amount" bigint NOT NULL,
  "voucher_id" uuid NULL,
  "receiver_name" text NOT NULL,
  "receiver_phone" text NOT NULL,
  "region_code" text NOT NULL,
  "postal_code" text NOT NULL,
  "administrative_area" text NOT NULL,
  "locality" text NOT NULL,
  "address_line1" text NOT NULL,
  "address_line2" text NULL,
  "buyer_note" text NOT NULL DEFAULT '',
  "shipping_option_handle" text NULL,
  "shipping_option_name" text NULL,
  "shipping_option_combined" boolean NULL,
  "handling_days" integer NOT NULL,
  "placed_at" timestamptz NOT NULL,
  "payment_due_at" timestamptz NOT NULL,
  "paid_at" timestamptz NULL,
  "handling_due_at" timestamptz NULL,
  "shipped_at" timestamptz NULL,
  "receipt_confirmed_at" timestamptz NULL,
  "completion_due_at" timestamptz NULL,
  "completed_at" timestamptz NULL,
  "cancelled_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "orders_order_no_key" UNIQUE ("order_no"),
  CONSTRAINT "orders_quote_acceptance_id_key" UNIQUE ("quote_acceptance_id"),
  CONSTRAINT "orders_checkout_id_fkey" FOREIGN KEY ("checkout_id") REFERENCES "ordering"."checkouts" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "orders_address_line1_check" CHECK ((char_length(address_line1) >= 1) AND (char_length(address_line1) <= 255)),
  CONSTRAINT "orders_address_line2_check" CHECK ((address_line2 IS NULL) OR ((char_length(address_line2) >= 1) AND (char_length(address_line2) <= 255))),
  CONSTRAINT "orders_amounts_check" CHECK ((items_subtotal >= 0) AND (shipping_fee >= 0) AND (discount_amount >= 0) AND (payable_amount >= 0)),
  CONSTRAINT "orders_buyer_note_check" CHECK ((char_length(buyer_note) <= 500) AND (buyer_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "orders_buyer_store_check" CHECK ((buyer_id > 0) AND (store_id > 0)),
  CONSTRAINT "orders_currency_check" CHECK (currency = 'TWD'::text),
  CONSTRAINT "orders_handling_days_check" CHECK (handling_days >= 0),
  CONSTRAINT "orders_order_no_check" CHECK ((char_length(order_no) >= 1) AND (char_length(order_no) <= 64)),
  CONSTRAINT "orders_receiver_name_check" CHECK (((char_length(receiver_name) >= 1) AND (char_length(receiver_name) <= 100)) AND (receiver_name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "orders_receiver_phone_check" CHECK (((char_length(receiver_phone) >= 1) AND (char_length(receiver_phone) <= 50)) AND (receiver_phone !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'::text)),
  CONSTRAINT "orders_region_code_check" CHECK (region_code ~ '^[A-Z]{2}$'::text),
  CONSTRAINT "orders_shipping_option_handle_check" CHECK ((shipping_option_handle IS NULL) OR ((char_length(shipping_option_handle) >= 1) AND (char_length(shipping_option_handle) <= 64))),
  CONSTRAINT "orders_shipping_option_name_check" CHECK ((shipping_option_name IS NULL) OR ((char_length(shipping_option_name) >= 1) AND (char_length(shipping_option_name) <= 50))),
  CONSTRAINT "orders_source_check" CHECK (((source_kind = 'CATALOG'::text) AND (checkout_id IS NOT NULL) AND (quote_acceptance_id IS NULL) AND (shipping_option_handle IS NOT NULL) AND (shipping_option_name IS NOT NULL) AND (shipping_option_combined IS NOT NULL)) OR ((source_kind = 'QUOTE'::text) AND (checkout_id IS NULL) AND (quote_acceptance_id IS NOT NULL) AND (shipping_option_handle IS NULL) AND (shipping_option_name IS NULL) AND (shipping_option_combined IS NULL))),
  CONSTRAINT "orders_source_kind_check" CHECK (source_kind = ANY (ARRAY['CATALOG'::text, 'QUOTE'::text])),
  CONSTRAINT "orders_status_check" CHECK (status = ANY (ARRAY['PENDING_PAYMENT'::text, 'PAID'::text, 'SHIPPED'::text, 'COMPLETED'::text, 'CANCELLED'::text])),
  CONSTRAINT "orders_tw_address_check" CHECK ((region_code <> 'TW'::text) OR ((administrative_area ~ '^[0-9]{5}$'::text) AND (locality ~ '^[0-9]{8}$'::text) AND ("left"(locality, 5) = administrative_area) AND (postal_code ~ '^[0-9]{3}$'::text)))
);
CREATE INDEX "orders_buyer_placed" ON "ordering"."orders" ("buyer_id", "placed_at" DESC, "id" DESC);
CREATE INDEX "orders_checkout" ON "ordering"."orders" ("checkout_id") WHERE (checkout_id IS NOT NULL);
CREATE INDEX "orders_status_completion_due" ON "ordering"."orders" ("completion_due_at") WHERE ((status = 'SHIPPED'::text) AND (completion_due_at IS NOT NULL));
CREATE INDEX "orders_status_handling_due" ON "ordering"."orders" ("handling_due_at") WHERE ((status = 'PAID'::text) AND (handling_due_at IS NOT NULL));
CREATE INDEX "orders_status_payment_due" ON "ordering"."orders" ("payment_due_at") WHERE (status = 'PENDING_PAYMENT'::text);
CREATE INDEX "orders_store_placed" ON "ordering"."orders" ("store_id", "placed_at" DESC, "id" DESC);
CREATE TABLE "ordering"."not_received_reports" (
  "id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  "status" text NOT NULL,
  "reason_code" text NULL,
  "description" text NULL,
  "reported_at" timestamptz NOT NULL,
  "respond_due_at" timestamptz NOT NULL,
  "responded_at" timestamptz NULL,
  "reject_reason" text NULL,
  "closed_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "not_received_reports_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "ordering"."orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "not_received_reports_description_check" CHECK ((description IS NULL) OR (char_length(description) <= 2000)),
  CONSTRAINT "not_received_reports_reason_code_check" CHECK ((reason_code IS NULL) OR ((char_length(reason_code) >= 1) AND (char_length(reason_code) <= 64))),
  CONSTRAINT "not_received_reports_reject_reason_check" CHECK ((reject_reason IS NULL) OR ((char_length(reject_reason) >= 1) AND (char_length(reject_reason) <= 500))),
  CONSTRAINT "not_received_reports_rejected_reason_check" CHECK ((status <> 'REJECTED'::text) OR (reject_reason IS NOT NULL)),
  CONSTRAINT "not_received_reports_status_check" CHECK (status = ANY (ARRAY['REPORTED'::text, 'APPROVED'::text, 'REJECTED'::text, 'WITHDRAWN'::text]))
);
CREATE UNIQUE INDEX "not_received_reports_open_order" ON "ordering"."not_received_reports" ("order_id") WHERE (status = 'REPORTED'::text);
CREATE INDEX "not_received_reports_order" ON "ordering"."not_received_reports" ("order_id", "reported_at" DESC, "id" DESC);
CREATE TABLE "ordering"."return_requests" (
  "id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  "status" text NOT NULL,
  "reason_code" text NOT NULL,
  "description" text NULL,
  "requested_at" timestamptz NOT NULL,
  "respond_due_at" timestamptz NOT NULL,
  "responded_at" timestamptz NULL,
  "reject_reason" text NULL,
  "ship_back_due_at" timestamptz NULL,
  "return_carrier_code" text NULL,
  "return_tracking_no" text NULL,
  "shipped_back_at" timestamptz NULL,
  "confirm_due_at" timestamptz NULL,
  "received_at" timestamptz NULL,
  "refund_amount" bigint NULL,
  "short_refund_reason" text NULL,
  "closed_at" timestamptz NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "return_requests_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "ordering"."orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "return_requests_carrier_check" CHECK ((return_carrier_code IS NULL) OR ((char_length(return_carrier_code) >= 1) AND (char_length(return_carrier_code) <= 64))),
  CONSTRAINT "return_requests_description_check" CHECK ((description IS NULL) OR (char_length(description) <= 2000)),
  CONSTRAINT "return_requests_reason_code_check" CHECK (reason_code = ANY (ARRAY['DEFECTIVE'::text, 'WRONG_ITEM'::text, 'NOT_AS_DESCRIBED'::text, 'CHANGE_OF_MIND'::text, 'OTHER'::text])),
  CONSTRAINT "return_requests_refund_amount_check" CHECK ((refund_amount IS NULL) OR (refund_amount >= 0)),
  CONSTRAINT "return_requests_reject_reason_check" CHECK ((reject_reason IS NULL) OR ((char_length(reject_reason) >= 1) AND (char_length(reject_reason) <= 500))),
  CONSTRAINT "return_requests_rejected_reason_check" CHECK ((status <> 'REJECTED'::text) OR (reject_reason IS NOT NULL)),
  CONSTRAINT "return_requests_short_refund_reason_check" CHECK ((short_refund_reason IS NULL) OR ((char_length(short_refund_reason) >= 1) AND (char_length(short_refund_reason) <= 500))),
  CONSTRAINT "return_requests_status_check" CHECK (status = ANY (ARRAY['REQUESTED'::text, 'APPROVED'::text, 'SHIPPED_BACK'::text, 'RECEIVED'::text, 'REJECTED'::text, 'WITHDRAWN'::text, 'LAPSED'::text])),
  CONSTRAINT "return_requests_tracking_check" CHECK ((return_tracking_no IS NULL) OR ((char_length(return_tracking_no) >= 1) AND (char_length(return_tracking_no) <= 128)))
);
CREATE UNIQUE INDEX "return_requests_open_order" ON "ordering"."return_requests" ("order_id") WHERE (status = ANY (ARRAY['REQUESTED'::text, 'APPROVED'::text, 'SHIPPED_BACK'::text]));
CREATE INDEX "return_requests_order" ON "ordering"."return_requests" ("order_id", "requested_at" DESC, "id" DESC);
CREATE TABLE "ordering"."after_sale_evidence" (
  "id" uuid NOT NULL,
  "return_request_id" uuid NULL,
  "not_received_report_id" uuid NULL,
  "asset_id" uuid NOT NULL,
  "role" text NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "after_sale_evidence_not_received_report_id_fkey" FOREIGN KEY ("not_received_report_id") REFERENCES "ordering"."not_received_reports" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "after_sale_evidence_return_request_id_fkey" FOREIGN KEY ("return_request_id") REFERENCES "ordering"."return_requests" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "after_sale_evidence_role_check" CHECK (role = ANY (ARRAY['BUYER_CLAIM'::text, 'SELLER_INSPECTION'::text])),
  CONSTRAINT "after_sale_evidence_target_check" CHECK ((((return_request_id IS NOT NULL))::integer + ((not_received_report_id IS NOT NULL))::integer) = 1)
);
CREATE INDEX "after_sale_evidence_not_received" ON "ordering"."after_sale_evidence" ("not_received_report_id") WHERE (not_received_report_id IS NOT NULL);
CREATE INDEX "after_sale_evidence_return" ON "ordering"."after_sale_evidence" ("return_request_id") WHERE (return_request_id IS NOT NULL);
CREATE TABLE "ordering"."cancellations" (
  "id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  "role" text NOT NULL,
  "reason_code" text NULL,
  "remark" text NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "cancellations_order_key" UNIQUE ("order_id"),
  CONSTRAINT "cancellations_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "ordering"."orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "cancellations_reason_code_check" CHECK ((reason_code IS NULL) OR ((char_length(reason_code) >= 1) AND (char_length(reason_code) <= 64))),
  CONSTRAINT "cancellations_remark_check" CHECK ((remark IS NULL) OR (char_length(remark) <= 500)),
  CONSTRAINT "cancellations_role_check" CHECK (role = ANY (ARRAY['BUYER'::text, 'SELLER'::text, 'SYSTEM'::text])),
  CONSTRAINT "cancellations_seller_reason_check" CHECK ((role <> 'SELLER'::text) OR (reason_code IS NOT NULL))
);
CREATE TABLE "ordering"."order_items" (
  "id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  "sku_id" uuid NULL,
  "product_id" uuid NULL,
  "product_title" text NOT NULL,
  "sku_name" text NOT NULL,
  "unit_price" bigint NOT NULL,
  "quantity" numeric(18,4) NOT NULL,
  "unit" text NOT NULL,
  "line_total" bigint NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "order_items_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "ordering"."orders" ("id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "order_items_price_check" CHECK ((unit_price >= 0) AND (line_total >= 0)),
  CONSTRAINT "order_items_quantity_check" CHECK (quantity > (0)::numeric),
  CONSTRAINT "order_items_title_check" CHECK (((char_length(product_title) >= 1) AND (char_length(product_title) <= 255)) AND ((char_length(sku_name) >= 1) AND (char_length(sku_name) <= 255))),
  CONSTRAINT "order_items_unit_check" CHECK ((char_length(unit) >= 1) AND (char_length(unit) <= 32))
);
CREATE INDEX "order_items_order" ON "ordering"."order_items" ("order_id");
CREATE TABLE "ordering"."order_shipping_profiles" (
  "id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  "profile_id" bigint NOT NULL,
  "profile_version" bigint NOT NULL,
  "zone_name" text NOT NULL,
  "is_rest_of_world" boolean NOT NULL,
  "option_id" bigint NOT NULL,
  "option_name" text NOT NULL,
  "rate_kind" text NOT NULL,
  "fee" bigint NOT NULL,
  "free_shipping_applied" boolean NOT NULL,
  "handling_days" integer NOT NULL,
  "transit_days_min" integer NOT NULL,
  "transit_days_max" integer NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "order_shipping_profiles_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "ordering"."orders" ("id") ON UPDATE NO ACTION ON DELETE CASCADE,
  CONSTRAINT "order_shipping_profiles_days_check" CHECK ((handling_days >= 0) AND (transit_days_min >= 0) AND (transit_days_max >= transit_days_min)),
  CONSTRAINT "order_shipping_profiles_fee_check" CHECK (fee >= 0),
  CONSTRAINT "order_shipping_profiles_ids_check" CHECK ((profile_id > 0) AND (profile_version >= 1) AND (option_id > 0)),
  CONSTRAINT "order_shipping_profiles_names_check" CHECK (((char_length(zone_name) >= 1) AND (char_length(zone_name) <= 50)) AND ((char_length(option_name) >= 1) AND (char_length(option_name) <= 50))),
  CONSTRAINT "order_shipping_profiles_rate_kind_check" CHECK (rate_kind = ANY (ARRAY['FLAT'::text, 'PER_ITEM'::text]))
);
CREATE INDEX "order_shipping_profiles_order" ON "ordering"."order_shipping_profiles" ("order_id");
CREATE TABLE "ordering"."shipments" (
  "id" uuid NOT NULL,
  "order_id" uuid NOT NULL,
  "carrier_code" text NOT NULL,
  "tracking_no" text NOT NULL,
  "shipped_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "shipments_order_id_fkey" FOREIGN KEY ("order_id") REFERENCES "ordering"."orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "shipments_carrier_check" CHECK ((char_length(carrier_code) >= 1) AND (char_length(carrier_code) <= 64)),
  CONSTRAINT "shipments_tracking_check" CHECK ((char_length(tracking_no) >= 1) AND (char_length(tracking_no) <= 128))
);
CREATE INDEX "shipments_order" ON "ordering"."shipments" ("order_id", "shipped_at", "id");
