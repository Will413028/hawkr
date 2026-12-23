ALTER TABLE "delegation"."admin_operation_audit_logs" DROP CONSTRAINT "admin_operation_audit_logs_action_check", ADD CONSTRAINT "admin_operation_audit_logs_action_check" CHECK (action = ANY (ARRAY['STOREFRONT_UPDATE'::text, 'PRODUCT_CREATE'::text, 'PRODUCT_UPDATE'::text, 'PRODUCT_PUBLISH'::text, 'PRODUCT_UNPUBLISH'::text, 'PRODUCT_BATCH_UNPUBLISH'::text, 'PRODUCT_DELETE'::text, 'PRODUCT_STOCK_ADJUST'::text, 'PRODUCT_STOCK_SET'::text, 'PRODUCT_DRAFT'::text, 'POST_CREATE'::text, 'POST_UPDATE'::text, 'POST_PUBLISH'::text, 'POST_UNPUBLISH'::text, 'POST_SCHEDULE'::text, 'POST_SCHEDULE_CANCEL'::text, 'POST_DELETE'::text, 'ORDER_PII_REVEAL'::text, 'ORDER_SHIP'::text, 'ORDER_CANCEL'::text, 'STOREFRONT_READ'::text, 'PRODUCT_READ'::text, 'POST_READ'::text, 'ORDER_READ'::text, 'AUDIT_CORRECTION'::text, 'MEDIA_UPLOAD'::text])), DROP CONSTRAINT "admin_operation_audit_logs_capability_check", ADD CONSTRAINT "admin_operation_audit_logs_capability_check" CHECK (capability = ANY (ARRAY['STOREFRONT_READ'::text, 'STOREFRONT_WRITE'::text, 'PRODUCTS_READ'::text, 'PRODUCTS_WRITE'::text, 'PRODUCTS_PUBLISH'::text, 'PRODUCTS_DELETE'::text, 'POSTS_READ'::text, 'POSTS_WRITE'::text, 'POSTS_PUBLISH'::text, 'POSTS_DELETE'::text, 'ORDERS_READ'::text, 'ORDERS_FULFILL'::text, 'ORDERS_REFUND'::text, 'MEDIA_UPLOAD'::text]));
ALTER TABLE "delegation"."delegated_operation_sessions" DROP CONSTRAINT "delegated_operation_sessions_capabilities_check", ADD CONSTRAINT "delegated_operation_sessions_capabilities_check" CHECK ((cardinality(capabilities) >= 1) AND (cardinality(capabilities) <= 14) AND (capabilities <@ ARRAY['STOREFRONT_READ'::text, 'STOREFRONT_WRITE'::text, 'PRODUCTS_READ'::text, 'PRODUCTS_WRITE'::text, 'PRODUCTS_PUBLISH'::text, 'PRODUCTS_DELETE'::text, 'POSTS_READ'::text, 'POSTS_WRITE'::text, 'POSTS_PUBLISH'::text, 'POSTS_DELETE'::text, 'ORDERS_READ'::text, 'ORDERS_FULFILL'::text, 'ORDERS_REFUND'::text, 'MEDIA_UPLOAD'::text]) AND (cardinality(capabilities) = (((((((((((((
CASE
    WHEN ('STOREFRONT_READ'::text = ANY (capabilities)) THEN 1
    ELSE 0
END +
CASE
    WHEN ('STOREFRONT_WRITE'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_READ'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_WRITE'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_PUBLISH'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_DELETE'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_READ'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_WRITE'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_PUBLISH'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_DELETE'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('ORDERS_READ'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('ORDERS_FULFILL'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('ORDERS_REFUND'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('MEDIA_UPLOAD'::text = ANY (capabilities)) THEN 1
    ELSE 0
END)));
ALTER TABLE "delegation"."seller_delegation_authorizations" DROP CONSTRAINT "seller_delegation_authorizations_capabilities_check", ADD CONSTRAINT "seller_delegation_authorizations_capabilities_check" CHECK ((cardinality(granted_capabilities) >= 1) AND (cardinality(granted_capabilities) <= 14) AND (granted_capabilities <@ ARRAY['STOREFRONT_READ'::text, 'STOREFRONT_WRITE'::text, 'PRODUCTS_READ'::text, 'PRODUCTS_WRITE'::text, 'PRODUCTS_PUBLISH'::text, 'PRODUCTS_DELETE'::text, 'POSTS_READ'::text, 'POSTS_WRITE'::text, 'POSTS_PUBLISH'::text, 'POSTS_DELETE'::text, 'ORDERS_READ'::text, 'ORDERS_FULFILL'::text, 'ORDERS_REFUND'::text, 'MEDIA_UPLOAD'::text]) AND (cardinality(granted_capabilities) = (((((((((((((
CASE
    WHEN ('STOREFRONT_READ'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END +
CASE
    WHEN ('STOREFRONT_WRITE'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_READ'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_WRITE'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_PUBLISH'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('PRODUCTS_DELETE'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_READ'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_WRITE'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_PUBLISH'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('POSTS_DELETE'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('ORDERS_READ'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('ORDERS_FULFILL'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('ORDERS_REFUND'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('MEDIA_UPLOAD'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END)));
