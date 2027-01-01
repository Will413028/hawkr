import { Code, ConnectError } from "@connectrpc/connect";
import { CLIENT_HEADER } from "@hawkr/api/connect/client-identity";
import { DELEGATED_SESSION_HEADER } from "@/lib/api/delegated-session-id";
import {
	connectBaseUrl,
	DELEGATED_BATCH_TIMEOUT_MS,
} from "@/lib/connect/transport";

const TIMEOUT_MS: Record<DelegatedUpstreamTimeout, number> = {
	mutation: 15_000,
	batch: DELEGATED_BATCH_TIMEOUT_MS,
};

export type DelegatedUpstreamTimeout = "mutation" | "batch";

export interface DelegatedCredentials {
	identityToken: string;
	sessionId: string;
}

export function delegatedUpstreamHeaders(
	credentials: DelegatedCredentials,
): Headers {
	return new Headers({
		Authorization: `Bearer ${credentials.identityToken}`,
		[DELEGATED_SESSION_HEADER]: credentials.sessionId,
	});
}

export const UPSTREAM_FAILURE = "UPSTREAM_FAILURE" as const;

export class DelegatedUpstreamUnavailableError extends Error {
	readonly timedOut: boolean;

	constructor(cause?: unknown) {
		super("delegated upstream unavailable");
		this.name = "DelegatedUpstreamUnavailableError";
		this.cause = cause;
		this.timedOut =
			(cause instanceof ConnectError && cause.code === Code.DeadlineExceeded) ||
			(cause instanceof Error &&
				(cause.name === "TimeoutError" || cause.name === "AbortError"));
	}
}

export interface DelegatedRpcRequest {
	procedure: string;
	timeout: DelegatedUpstreamTimeout;
	credentials: DelegatedCredentials;
	visitorIp?: string | null;
	contentType: string;
	protocolVersion: string | null;
	acceptLanguage: string | null;
	clientIdentity: string | null;
	clientTimeoutMs?: number | null;
	body: ArrayBuffer;
}

export function clampTimeoutMs(
	ceilingMs: number,
	clientTimeoutMs: number | null | undefined,
): number {
	if (
		clientTimeoutMs === null ||
		clientTimeoutMs === undefined ||
		!Number.isFinite(clientTimeoutMs) ||
		clientTimeoutMs <= 0
	) {
		return ceilingMs;
	}
	return Math.min(ceilingMs, Math.floor(clientTimeoutMs));
}

export async function callDelegatedRpc(
	request: DelegatedRpcRequest,
): Promise<Response> {
	const url = `${connectBaseUrl(false)}${request.procedure}`;
	const headers = delegatedUpstreamHeaders(request.credentials);
	headers.set("Content-Type", request.contentType);
	if (request.protocolVersion !== null) {
		headers.set("Connect-Protocol-Version", request.protocolVersion);
	}
	if (request.acceptLanguage !== null) {
		headers.set("Accept-Language", request.acceptLanguage);
	}
	if (request.clientIdentity !== null) {
		headers.set(CLIENT_HEADER, request.clientIdentity);
	}
	const timeoutMs = clampTimeoutMs(
		TIMEOUT_MS[request.timeout],
		request.clientTimeoutMs,
	);
	headers.set("Connect-Timeout-Ms", String(timeoutMs));
	const { signOriginAuth, ORIGIN_AUTH_HEADER } = await import(
		"@/lib/api/origin-auth.server"
	);
	const attestation = await signOriginAuth({
		method: "POST",
		url,
		visitorIp: request.visitorIp ?? undefined,
	});
	if (attestation) headers.set(ORIGIN_AUTH_HEADER, attestation);
	try {
		return await fetch(url, {
			method: "POST",
			headers,
			body: request.body,
			cache: "no-store",
			redirect: "manual",
			signal: AbortSignal.timeout(timeoutMs),
		});
	} catch (error) {
		throw new DelegatedUpstreamUnavailableError(error);
	}
}

export function delegatedJson(
	body: { code: number | string; data?: unknown; traceId?: string | null },
	status: number,
): Response {
	return Response.json(
		{
			code: body.code,
			...(body.data === undefined ? {} : { data: body.data }),
			...(body.traceId ? { traceId: body.traceId } : {}),
		},
		{ status, headers: { "Cache-Control": "private, no-store" } },
	);
}
