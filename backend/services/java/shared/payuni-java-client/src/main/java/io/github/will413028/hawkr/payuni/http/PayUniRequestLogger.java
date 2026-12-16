package io.github.will413028.hawkr.payuni.http;

public interface PayUniRequestLogger {
    PayUniRequestLogger NOOP = ctx -> { };

    void onExchange(PayUniExchangeContext ctx);
}
