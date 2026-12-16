import { ApiClientError } from "@/services/api-error";

type TaggableEvent = { tags?: Record<string, unknown> };
type SentryHint = { originalException?: unknown };

export function tagBackendTrace<T extends TaggableEvent>(
	event: T,
	hint?: SentryHint,
): T & TaggableEvent {
	const ex = hint?.originalException;
	if (ex instanceof ApiClientError && ex.traceId) {
		if (event.tags === undefined) {
			event.tags = {};
		}
		event.tags.backend_trace_id = ex.traceId;
	}
	return event;
}
