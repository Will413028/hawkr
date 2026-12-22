import type { DescService } from "@bufbuild/protobuf";
import {
	type Client,
	Code,
	ConnectError,
	createClient,
} from "@connectrpc/connect";
import { SocialAppService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import {
	connectBaseUrl,
	DELEGATED_BATCH_TIMEOUT_MS,
	publicTransport,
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
		"X-Delegation-Session": credentials.sessionId,
	});
}

export interface DelegatedUpstreamResult {
	ok: boolean;
	status: number;

	code: number | null;
	data: unknown;
	traceId: string | null;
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

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

export interface DelegatedRpcRequest {
	procedure: string;
	timeout: DelegatedUpstreamTimeout;
	credentials: DelegatedCredentials;
	visitorIp?: string | null;
	contentType: string;
	protocolVersion: string | null;
	acceptLanguage: string | null;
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

export async function callDelegatedConnect<
	S extends DescService = typeof SocialAppService,
>(request: {
	service?: S;

	call: (
		client: Client<S>,
		options: { headers: Headers; timeoutMs: number },
	) => Promise<unknown>;
	timeout: DelegatedUpstreamTimeout;
	credentials: DelegatedCredentials;
	visitorIp?: string | null;
}): Promise<DelegatedUpstreamResult> {
	const client = createClient(
		(request.service ?? SocialAppService) as S,
		publicTransport({
			locale: "zh-TW",
			visitorIp: request.visitorIp ?? undefined,
			noStore: true,
		}),
	);
	const headers = delegatedUpstreamHeaders(request.credentials);
	try {
		const data = await request.call(client, {
			headers,
			timeoutMs: TIMEOUT_MS[request.timeout],
		});
		return { ok: true, status: 200, code: 0, data, traceId: null };
	} catch (raw) {
		const error = ConnectError.from(raw);
		const failure = connectFailure(error);
		if (failure === null) throw new DelegatedUpstreamUnavailableError(raw);
		return { ok: false, data: null, traceId: null, ...failure };
	}
}

function connectFailure(
	error: ConnectError,
): { status: number; code: number } | null {
	switch (error.code) {
		case Code.Unauthenticated:
			return { status: 401, code: 401 };
		case Code.PermissionDenied:
			return { status: 403, code: 9262 };
		case Code.NotFound:
			return { status: 404, code: 9275 };
		case Code.InvalidArgument:
			return { status: 400, code: 9260 };
		case Code.Aborted:
			return { status: 409, code: 9266 };
		case Code.ResourceExhausted:
			return { status: 429, code: 9273 };
		case Code.FailedPrecondition:
			return { status: 409, code: 9280 };
		case Code.Unavailable:
		case Code.DeadlineExceeded:
		case Code.Canceled:
			return null;
		default:
			return { status: 502, code: 9280 };
	}
}
