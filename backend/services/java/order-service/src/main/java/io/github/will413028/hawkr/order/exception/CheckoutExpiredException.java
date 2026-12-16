package io.github.will413028.hawkr.order.exception;

public class CheckoutExpiredException extends RuntimeException {
    public CheckoutExpiredException() {
        super("結帳已過期，請重新預覽");
    }
}
