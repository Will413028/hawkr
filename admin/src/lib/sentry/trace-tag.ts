import { Code, ConnectError } from "@connectrpc/connect";

type TaggableEvent = { tags?: Record<string, unknown> };
type SentryHint = { originalException?: unknown };

export function tagBackendTrace<T extends TaggableEvent>(
	event: T,
	hint?: SentryHint,
): T & TaggableEvent {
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
