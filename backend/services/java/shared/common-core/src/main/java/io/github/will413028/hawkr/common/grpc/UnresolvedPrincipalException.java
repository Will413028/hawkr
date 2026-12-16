package io.github.will413028.hawkr.common.grpc;

import java.util.List;

public class UnresolvedPrincipalException extends RuntimeException {
    private final String idKind;
    private final List<Long> unresolvedIds;

    public UnresolvedPrincipalException(String idKind, List<Long> unresolvedIds) {
        super("principal 反解失敗：" + idKind + "=" + unresolvedIds
                + " 查無在架資料（軟刪除或不存在），其解析結果是未經驗證的 echo-back，不可用於身分比對");
        this.idKind = idKind;
        this.unresolvedIds = List.copyOf(unresolvedIds);
    }

    public String idKind() {
        return idKind;
    }

    public List<Long> unresolvedIds() {
        return unresolvedIds;
    }
}
