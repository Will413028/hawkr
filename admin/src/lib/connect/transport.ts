import {
	ConnectError,
	type Interceptor,
	type Transport,
} from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import { classifyError, factsFromError } from "@hawkr/api/connect/errors";
import { retryInterceptor } from "@hawkr/api/connect/retry";

const TIMEOUT_MS = 10_000;

export interface AdminTransportOptions {
	onUnauthenticated?: () => void;
}

export function adminTransport(opts: AdminTransportOptions = {}): Transport {
	const interceptors: Interceptor[] = [retryInterceptor()];
	if (opts.onUnauthenticated) {
		interceptors.unshift(sessionInterceptor(opts.onUnauthenticated));
	}
	return createConnectTransport({
		baseUrl: "/api/bff",
		useHttpGet: true,
		defaultTimeoutMs: TIMEOUT_MS,
		interceptors,
	});
}

export function sessionInterceptor(onUnauthenticated: () => void): Interceptor {
	return (next) => async (req) => {
		try {
			return await next(req);
		} catch (raw) {
			const err = ConnectError.from(raw);
			const message = req.stream ? undefined : req.message;
			const d = classifyError(factsFromError(err, req.method, message));
			if (d.action === "reauthenticate") onUnauthenticated();
			throw raw;
		}
	};
}
