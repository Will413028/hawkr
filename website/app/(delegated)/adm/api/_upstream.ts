import type { DescService } from "@bufbuild/protobuf";
import {
	type Client,
	Code,
	ConnectError,
	createClient,
} from "@connectrpc/connect";
import { SocialDelegatedService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import { getEnv } from "@/lib/config/env";
import {
	connectBaseUrl,
	DELEGATED_BATCH_TIMEOUT_MS,
	publicTransport,
} from "@/lib/connect/transport";

const TIMEOUT_MS: Record<DelegatedUpstreamTimeout, number> = {
	session: 10_000,
	mutation: 15_000,
	batch: DELEGATED_BATCH_TIMEOUT_MS,
	file: 100_000,
};

export type DelegatedUpstreamTimeout =
	| "session"
	| "mutation"
	| "batch"
	| "file";

export interface DelegatedUpstreamRequest {
	method: "GET" | "POST" | "PATCH" | "DELETE";

	path: string;
	timeout: DelegatedUpstreamTimeout;

	credential?: string | null;
	idempotencyKey?: string | null;

	visitorIp?: string | null;
	json?: unknown;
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

export async function callDelegatedUpstream(
	request: DelegatedUpstreamRequest,
): Promise<DelegatedUpstreamResult> {
	const url = `${getEnv().serverApiBase}${request.path}`;
	const headers = new Headers({
		"X-Requested-With": "XMLHttpRequest",
	});
	if (request.credential) {
		headers.set("X-HK-Operation-Session", request.credential);
	}
	if (request.idempotencyKey) {
		headers.set("Idempotency-Key", request.idempotencyKey);
	}
	if (request.json !== undefined) {
		headers.set("Content-Type", "application/json");
	}
	const { signOriginAuth, ORIGIN_AUTH_HEADER } = await import(
		"@/lib/api/origin-auth.server"
	);
	const attestation = await signOriginAuth({
		method: request.method,
		url,
		visitorIp: request.visitorIp ?? undefined,
	});
	if (attestation) headers.set(ORIGIN_AUTH_HEADER, attestation);

	let response: Response;
	try {
		response = await fetch(url, {
			method: request.method,
			headers,
			body:
				request.json === undefined ? undefined : JSON.stringify(request.json),
			cache: "no-store",
			redirect: "manual",
			signal: AbortSignal.timeout(TIMEOUT_MS[request.timeout]),
		});
	} catch (error) {
		throw new DelegatedUpstreamUnavailableError(error);
	}

	let payload: unknown = null;
	try {
		payload = await response.json();
	} catch {
		payload = null;
	}
	const envelope = isRecord(payload) ? payload : null;
	const code =
		envelope && typeof envelope.code === "number" ? envelope.code : null;
	return {
		ok: response.ok && code === 0,
		status: response.status,
		code,
		data: envelope ? (envelope.data ?? null) : null,
		traceId:
			envelope && typeof envelope.traceId === "string"
				? envelope.traceId
				: null,
	};
}

export interface DelegatedFileRequest {
	method: "GET" | "PUT";

	path: string;
	timeout: DelegatedUpstreamTimeout;
	credential: string;
	visitorIp?: string | null;

	body?: ArrayBuffer;
}

export async function callDelegatedFile(
	request: DelegatedFileRequest,
): Promise<Response> {
	const url = `${connectBaseUrl(false)}${request.path}`;
	const headers = new Headers({
		"X-HK-Operation-Session": request.credential,
	});
	if (request.body !== undefined) {
		headers.set("Content-Type", "application/octet-stream");
		headers.set("Content-Length", String(request.body.byteLength));
	}
	const { signOriginAuth, ORIGIN_AUTH_HEADER } = await import(
		"@/lib/api/origin-auth.server"
	);
	const attestation = await signOriginAuth({
		method: request.method,
		url,
		visitorIp: request.visitorIp ?? undefined,
	});
	if (attestation) headers.set(ORIGIN_AUTH_HEADER, attestation);
	try {
		return await fetch(url, {
			method: request.method,
			headers,
			body: request.body,
			cache: "no-store",
			redirect: "manual",
			signal: AbortSignal.timeout(TIMEOUT_MS[request.timeout]),
		});
	} catch (error) {
		throw new DelegatedUpstreamUnavailableError(error);
	}
}

export interface DelegatedRpcRequest {
	procedure: string;
	timeout: DelegatedUpstreamTimeout;
	credential: string;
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

export async function assertDelegatedTarget(request: {
	credential: string;
	storeId: string;
	visitorIp?: string | null;
}): Promise<DelegatedUpstreamResult | null> {
	const current = await callDelegatedUpstream({
		method: "GET",
		path: "/admin/delegated-operations/current",
		timeout: "session",
		credential: request.credential,
		visitorIp: request.visitorIp,
	});
	if (!current.ok) return current;
	if (targetStoreIdOf(current.data) !== request.storeId) {
		return {
			ok: false,
			status: 403,
			code: 9262,
			data: null,
			traceId: current.traceId,
		};
	}
	return null;
}

export async function callDelegatedRpc(
	request: DelegatedRpcRequest,
): Promise<Response> {
	const url = `${connectBaseUrl(false)}${request.procedure}`;
	const headers = new Headers({
		"X-HK-Operation-Session": request.credential,
		"Content-Type": request.contentType,
	});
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

export function targetStoreIdOf(data: unknown): string | null {
	if (!isRecord(data) || !isRecord(data.target)) return null;
	const storeId = data.target.storeId;
	return typeof storeId === "string" && storeId !== "" ? storeId : null;
}

export async function callDelegatedConnect<
	S extends DescService = typeof SocialDelegatedService,
>(request: {
	service?: S;

	call: (
		client: Client<S>,
		options: { headers: Headers; timeoutMs: number },
	) => Promise<unknown>;
	timeout: DelegatedUpstreamTimeout;
	credential: string;

	storeId?: string;
	visitorIp?: string | null;
}): Promise<DelegatedUpstreamResult> {
	if (request.storeId !== undefined) {
		const mismatch = await assertDelegatedTarget({
			credential: request.credential,
			storeId: request.storeId,
			visitorIp: request.visitorIp,
		});
		if (mismatch) return mismatch;
	}
	const client = createClient(
		(request.service ?? SocialDelegatedService) as S,
		publicTransport({
			locale: "zh-TW",
			visitorIp: request.visitorIp ?? undefined,
		}),
	);
	const headers = new Headers({ "X-HK-Operation-Session": request.credential });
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
			return { status: 401, code: 9271 };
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
