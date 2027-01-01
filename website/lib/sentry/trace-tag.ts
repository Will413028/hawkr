import { Code, ConnectError } from "@connectrpc/connect";

export type TaggableEvent = { tags?: Record<string, unknown> };
export type SentryHint = { originalException?: unknown };

export function tagBackendTrace<T extends TaggableEvent>(
	event: T,
	hint?: SentryHint,
): T {
	const ex = hint?.originalException;
	if (ex instanceof ConnectError) {
		if (event.tags === undefined) {
			event.tags = {};
		}
		const traceId = ex.metadata.get("x-trace-id");
		if (traceId) event.tags.backend_trace_id = traceId;
		event.tags.connect_code = Code[ex.code];
	}
	return event;
}
