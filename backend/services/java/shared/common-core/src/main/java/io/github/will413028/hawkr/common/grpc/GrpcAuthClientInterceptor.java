package io.github.will413028.hawkr.common.grpc;

import io.grpc.CallOptions;
import io.grpc.Channel;
import io.grpc.ClientCall;
import io.grpc.ClientInterceptor;
import io.grpc.ForwardingClientCall;
import io.grpc.Metadata;
import io.grpc.MethodDescriptor;

public class GrpcAuthClientInterceptor implements ClientInterceptor {
    private static final Metadata.Key<String> KEY_INTERNAL_SERVICE =
            Metadata.Key.of(GrpcAuthContext.HEADER_INTERNAL_SERVICE, Metadata.ASCII_STRING_MARSHALLER);

    private static final Metadata.Key<String> KEY_INTERNAL_TS =
            Metadata.Key.of(GrpcAuthContext.HEADER_INTERNAL_TS, Metadata.ASCII_STRING_MARSHALLER);

    private static final Metadata.Key<String> KEY_INTERNAL_NONCE =
            Metadata.Key.of(GrpcAuthContext.HEADER_INTERNAL_NONCE, Metadata.ASCII_STRING_MARSHALLER);

    private static final Metadata.Key<String> KEY_INTERNAL_SIG =
            Metadata.Key.of(GrpcAuthContext.HEADER_INTERNAL_SIG, Metadata.ASCII_STRING_MARSHALLER);

    private static final Metadata.Key<String> KEY_ACCOUNT_ID =
            Metadata.Key.of(GrpcAuthContext.HEADER_ACCOUNT_ID, Metadata.ASCII_STRING_MARSHALLER);

    private static final Metadata.Key<String> KEY_ACCOUNT_TYPE =
            Metadata.Key.of(GrpcAuthContext.HEADER_ACCOUNT_TYPE, Metadata.ASCII_STRING_MARSHALLER);

    private final String serviceName;

    public GrpcAuthClientInterceptor(String serviceName) {
        this.serviceName = serviceName;
    }

    @Override
    public <ReqT, RespT> ClientCall<ReqT, RespT> interceptCall(
            MethodDescriptor<ReqT, RespT> method,
            CallOptions callOptions,
            Channel next) {
        return new ForwardingClientCall.SimpleForwardingClientCall<>(
                next.newCall(method, callOptions)) {
            @Override
            public void start(Listener<RespT> responseListener, Metadata headers) {
                headers.put(KEY_INTERNAL_SERVICE, serviceName);

                Long accountId = GrpcAuthContext.ACCOUNT_ID.get();
                String accountIdOrEmpty = (accountId != null && accountId > 0) ? String.valueOf(accountId) : "";
                if (!accountIdOrEmpty.isEmpty()) {
                    headers.put(KEY_ACCOUNT_ID, accountIdOrEmpty);
                }

                String accountType = GrpcAuthContext.ACCOUNT_TYPE.get();
                if (accountType != null && !accountType.isBlank()) {
                    headers.put(KEY_ACCOUNT_TYPE, accountType);
                }

                if (InternalAuthConfig.hasSecret()) {
                    String ts = InternalAuthSigner.currentTs();
                    String nonce = InternalAuthSigner.newNonce();
                    String sig = InternalAuthSigner.sign(
                            InternalAuthConfig.secret(),
                            InternalAuthSigner.canonical(serviceName, ts, nonce, accountIdOrEmpty));
                    headers.put(KEY_INTERNAL_TS, ts);
                    headers.put(KEY_INTERNAL_NONCE, nonce);
                    headers.put(KEY_INTERNAL_SIG, sig);
                }

                super.start(responseListener, headers);
            }
        };
    }
}
