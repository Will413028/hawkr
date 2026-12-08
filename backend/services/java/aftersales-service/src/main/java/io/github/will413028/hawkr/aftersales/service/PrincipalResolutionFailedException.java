package io.github.will413028.hawkr.aftersales.service;

public class PrincipalResolutionFailedException extends RuntimeException {
    public PrincipalResolutionFailedException(String what, Long id, Throwable cause) {
        super("事件身分欄位解析失敗，本輪跳過等待下一個 tick 重試: " + what + ", id=" + id, cause);
    }

    public PrincipalResolutionFailedException(String what, Long id) {
        this(what, id, null);
    }
}
