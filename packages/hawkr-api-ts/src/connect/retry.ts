import { ConnectError, type Interceptor } from "@connectrpc/connect";
import { classifyError, factsFromError } from "./errors";

export interface RetryOptions {
	server?: boolean;
	sleep?: (ms: number) => Promise<void>;
	jitter?: () => number;
}

export function retryInterceptor(opts: RetryOptions = {}): Interceptor {
	const maxRetries = opts.server ? 1 : 2;
	const sleep =
		opts.sleep ??
		((ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms)));
	const jitter = opts.jitter ?? Math.random;
	return (next) => async (req) => {
		if (req.stream) return next(req);
		for (let retry = 0; ; retry++) {
			try {
				return await next(req);
			} catch (raw) {
				if (retry >= maxRetries || req.signal.aborted) throw raw;
				const err = ConnectError.from(raw);
				const d = classifyError(factsFromError(err, req.method, req.message));
				if (d.action !== "retry") throw raw;
				if (opts.server) {
					if (d.retryDelayMs !== undefined) throw raw;
					continue;
				}
				await sleep(d.retryDelayMs ?? backoff(retry, jitter()));
			}
		}
	};
}

function backoff(retry: number, jitter: number): number {
	const capped = Math.min(200 * 2 ** retry, 2000);
	return capped + capped * jitter;
}
