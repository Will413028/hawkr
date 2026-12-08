package io.github.will413028.hawkr.product.exception;

public class ProductAccessDeniedException extends RuntimeException {
    private final String productId;
    private final String reason;

    public ProductAccessDeniedException(String productId, String reason) {
        super("無權存取商品: " + productId + " - " + reason);
        this.productId = productId;
        this.reason = reason;
    }

    public String getProductId() {
        return productId;
    }

    public String getReason() {
        return reason;
    }
}
