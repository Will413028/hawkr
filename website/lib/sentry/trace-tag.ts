import { ApiClientError, type ApiEnvelope } from "../api/client";

export type TaggableEvent = { tags?: Record<string, unknown> };
export type SentryHint = { originalException?: unknown };

export function tagBackendTrace<T extends TaggableEvent>(
	event: T,
	hint?: SentryHint,
): T {
	const ex = hint?.originalException;
	if (ex instanceof ApiClientError) {
		const traceId = (ex.payload as ApiEnvelope<unknown> | undefined)?.traceId;
		if (
			(typeof traceId === "string" && traceId) ||
			ex.apiEndpoint ||
			ex.apiMethod ||
			ex.apiMode ||
			ex.apiRole ||
			ex.status
		) {
			if (event.tags === undefined) {
				event.tags = {};
			}
			if (typeof traceId === "string" && traceId) {
				event.tags.backend_trace_id = traceId;
			}
			if (ex.apiEndpoint) event.tags.api_endpoint = ex.apiEndpoint;
			if (ex.apiMethod) event.tags.api_method = ex.apiMethod;
			if (ex.apiMode) event.tags.api_mode = ex.apiMode;
			if (ex.apiRole) event.tags.api_role = ex.apiRole;
			event.tags.http_status = String(ex.status);
		}
	}
	return event;
}
