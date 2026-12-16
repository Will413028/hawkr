package io.github.will413028.hawkr.common.grpc;

import java.util.Set;

public final class DelegationCapability {
    public static final String STOREFRONT_READ = "storefront.read";
    public static final String STOREFRONT_WRITE = "storefront.write";
    public static final String PRODUCTS_READ = "products.read";
    public static final String PRODUCTS_WRITE = "products.write";
    public static final String PRODUCTS_PUBLISH = "products.publish";
    public static final String POSTS_READ = "posts.read";
    public static final String POSTS_WRITE = "posts.write";
    public static final String POSTS_PUBLISH = "posts.publish";
    public static final String ORDERS_READ = "orders.read";

    public static final Set<String> ALL = Set.of(
            STOREFRONT_READ, STOREFRONT_WRITE,
            PRODUCTS_READ, PRODUCTS_WRITE, PRODUCTS_PUBLISH,
            POSTS_READ, POSTS_WRITE, POSTS_PUBLISH,
            ORDERS_READ);

    private DelegationCapability() {}

    public static boolean requiresAuditLog(String capability) {
        return capability != null
                && (capability.endsWith(".write") || capability.endsWith(".publish"));
    }
}
