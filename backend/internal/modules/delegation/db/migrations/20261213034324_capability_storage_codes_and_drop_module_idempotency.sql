ALTER TABLE "delegation"."admin_operation_audit_logs" DROP CONSTRAINT "admin_operation_audit_logs_capability_check";
ALTER TABLE "delegation"."delegated_operation_sessions" DROP CONSTRAINT "delegated_operation_sessions_capabilities_check";
ALTER TABLE "delegation"."seller_delegation_authorizations" DROP CONSTRAINT "seller_delegation_authorizations_capabilities_check";
UPDATE "delegation"."delegated_operation_sessions" SET "capabilities" = ARRAY(SELECT upper(replace(u.c, '.', '_')) FROM unnest("capabilities") WITH ORDINALITY AS u(c, n) ORDER BY u.n);
UPDATE "delegation"."seller_delegation_authorizations" SET "granted_capabilities" = ARRAY(SELECT upper(replace(u.c, '.', '_')) FROM unnest("granted_capabilities") WITH ORDINALITY AS u(c, n) ORDER BY u.n);
UPDATE "delegation"."admin_operation_audit_logs" SET "capability" = upper(replace("capability", '.', '_'));
UPDATE "delegation"."delegation_authorization_audit_logs" SET "capabilities_before" = ARRAY(SELECT upper(replace(u.c, '.', '_')) FROM unnest("capabilities_before") WITH ORDINALITY AS u(c, n) ORDER BY u.n) WHERE "capabilities_before" IS NOT NULL;
UPDATE "delegation"."delegation_authorization_audit_logs" SET "capabilities_after" = ARRAY(SELECT upper(replace(u.c, '.', '_')) FROM unnest("capabilities_after") WITH ORDINALITY AS u(c, n) ORDER BY u.n) WHERE "capabilities_after" IS NOT NULL;
ALTER TABLE "delegation"."admin_operation_audit_logs" ADD CONSTRAINT "admin_operation_audit_logs_capability_check" CHECK (capability = ANY (ARRAY['STOREFRONT_READ'::text, 'STOREFRONT_WRITE'::text, 'PRODUCTS_READ'::text, 'PRODUCTS_WRITE'::text, 'PRODUCTS_PUBLISH'::text, 'PRODUCTS_DELETE'::text, 'POSTS_READ'::text, 'POSTS_WRITE'::text, 'POSTS_PUBLISH'::text, 'ORDERS_READ'::text, 'MEDIA_UPLOAD'::text]));
ALTER TABLE "delegation"."delegated_operation_sessions" ADD CONSTRAINT "delegated_operation_sessions_capabilities_check" CHECK ((cardinality(capabilities) >= 1) AND (cardinality(capabilities) <= 11) AND (capabilities <@ ARRAY['STOREFRONT_READ'::text, 'STOREFRONT_WRITE'::text, 'PRODUCTS_READ'::text, 'PRODUCTS_WRITE'::text, 'PRODUCTS_PUBLISH'::text, 'PRODUCTS_DELETE'::text, 'POSTS_READ'::text, 'POSTS_WRITE'::text, 'POSTS_PUBLISH'::text, 'ORDERS_READ'::text, 'MEDIA_UPLOAD'::text]) AND (cardinality(capabilities) = ((((((((((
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
    WHEN ('ORDERS_READ'::text = ANY (capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('MEDIA_UPLOAD'::text = ANY (capabilities)) THEN 1
    ELSE 0
END))), DROP COLUMN "idempotency_key";
ALTER TABLE "delegation"."delegation_authorization_audit_logs" DROP COLUMN "idempotency_key";
ALTER TABLE "delegation"."seller_delegation_authorizations" ADD CONSTRAINT "seller_delegation_authorizations_capabilities_check" CHECK ((cardinality(granted_capabilities) >= 1) AND (cardinality(granted_capabilities) <= 11) AND (granted_capabilities <@ ARRAY['STOREFRONT_READ'::text, 'STOREFRONT_WRITE'::text, 'PRODUCTS_READ'::text, 'PRODUCTS_WRITE'::text, 'PRODUCTS_PUBLISH'::text, 'PRODUCTS_DELETE'::text, 'POSTS_READ'::text, 'POSTS_WRITE'::text, 'POSTS_PUBLISH'::text, 'ORDERS_READ'::text, 'MEDIA_UPLOAD'::text]) AND (cardinality(granted_capabilities) = ((((((((((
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
    WHEN ('ORDERS_READ'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END) +
CASE
    WHEN ('MEDIA_UPLOAD'::text = ANY (granted_capabilities)) THEN 1
    ELSE 0
END)));
