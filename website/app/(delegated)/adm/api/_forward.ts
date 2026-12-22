import type { DescService } from "@bufbuild/protobuf";
import type { Client } from "@connectrpc/connect";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { SellerCatalogAppService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { SocialAppService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import {
	DELEGATED_SESSION_HEADER,
	isDelegatedSessionId,
} from "@/lib/api/delegated-session-id";
import { requestHost, servesWorkspace } from "@/lib/config/workspace-host";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import {
	assertDelegatedBrowserRequest,
	DelegatedRequestRejectedError,
	readIdempotencyKey,
} from "./_csrf";
import {
	callDelegatedConnect,
	callDelegatedRpc,
	type DelegatedCredentials,
	type DelegatedUpstreamResult,
	type DelegatedUpstreamTimeout,
	DelegatedUpstreamUnavailableError,
	delegatedJson,
	UPSTREAM_FAILURE,
} from "./_upstream";

export { UPSTREAM_FAILURE } from "./_upstream";

const NUMERIC_ID_PATTERN = /^\d{1,19}$/;

const POST_ID_PATTERN =
	/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

const STAGED_TOKEN_PATTERN = /^[A-Za-z0-9._~-]{1,1024}$/;

function segment(value: string, pattern: RegExp): string {
	if (!pattern.test(value)) {
		throw new DelegatedRequestRejectedError("INVALID_PATH_PARAM", 400);
	}
	return value;
}

export function numericSegment(value: string): string {
	return segment(value, NUMERIC_ID_PATTERN);
}

export function postIdSegment(value: string): string {
	return segment(value, POST_ID_PATTERN);
}

export function stagedTokenSegment(value: string): string {
	return segment(value, STAGED_TOKEN_PATTERN);
}

function respond(result: DelegatedUpstreamResult): Response {
	if (result.ok) {
		return delegatedJson(
			{ code: 0, data: result.data ?? null, traceId: result.traceId },
			200,
		);
	}
	if (result.code !== null && result.status >= 400 && result.status <= 599) {
		return delegatedJson(
			{ code: result.code, traceId: result.traceId },
			result.status,
		);
	}
	return delegatedJson(
		{ code: UPSTREAM_FAILURE, traceId: result.traceId },
		502,
	);
}

function rejection(error: DelegatedRequestRejectedError): Response {
	return delegatedJson({ code: error.code }, error.status);
}

async function readJsonBody(request: Request): Promise<unknown> {
	const raw = await request.text();
	if (raw === "") return undefined;
	try {
		return JSON.parse(raw);
	} catch {
		throw new DelegatedRequestRejectedError("INVALID_BODY", 400);
	}
}

function buildQuery(request: Request, allowed: readonly string[]): string {
	const incoming = new URL(request.url).searchParams;
	const out = new URLSearchParams();
	for (const [key, value] of incoming) {
		if (!allowed.includes(key)) {
			throw new DelegatedRequestRejectedError("INVALID_QUERY", 400);
		}
		out.append(key, value);
	}
	const query = out.toString();
	return query === "" ? "" : `?${query}`;
}

const IDENTITY_HEADER = "cf-access-jwt-assertion";

const IDENTITY_TOKEN_PATTERN = /^[\x21-\x7e]{1,16384}$/;

function readAdminIdentity(request: Request): string | null {
	const asserted =
		request.headers.get(IDENTITY_HEADER) ??
		(process.env.NODE_ENV === "production"
			? null
			: process.env.ADMIN_DEV_TOKEN);
	return asserted && IDENTITY_TOKEN_PATTERN.test(asserted) ? asserted : null;
}

function assertWorkspaceHost(request: Request): void {
	if (!servesWorkspace(requestHost(request))) {
		throw new DelegatedRequestRejectedError("HOST_REJECTED", 404);
	}
}

function readCredentials(request: Request): DelegatedCredentials {
	const identityToken = readAdminIdentity(request);
	if (!identityToken) {
		throw new DelegatedRequestRejectedError("IDENTITY_MISSING", 401);
	}
	const sessionId = request.headers.get(DELEGATED_SESSION_HEADER) ?? "";
	if (!isDelegatedSessionId(sessionId)) {
		throw new DelegatedRequestRejectedError("INVALID_PATH_PARAM", 400);
	}
	return { identityToken, sessionId };
}

export function refuseDelegatedWrite(request: Request): Response {
	try {
		assertWorkspaceHost(request);
		assertDelegatedBrowserRequest(request);
		readCredentials(request);
		readIdempotencyKey(request);
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) return rejection(error);
		throw error;
	}
	return delegatedJson({ code: 503 }, 503);
}

export interface DelegatedConnectInput {
	json: unknown;
	query: URLSearchParams;

	requestId: string | null;
}

type DelegatedConnectCall<S extends DescService = typeof SocialAppService> = (
	client: Client<S>,
	options: { headers: Headers; timeoutMs: number },
) => Promise<unknown>;

export interface DelegatedConnectSpec<
	S extends DescService = typeof SocialAppService,
> {
	service?: S;
	method: "GET" | "POST" | "PATCH";
	timeout: DelegatedUpstreamTimeout;

	query?: readonly string[];

	build: (input: DelegatedConnectInput) => DelegatedConnectCall<S>;
}

const IDEMPOTENCY_HEX = /^(?:adm-)?([0-9a-f]{32})$/;

function requestIdFromIdempotencyKey(key: string | null): string | null {
	if (key === null) return null;
	const m = IDEMPOTENCY_HEX.exec(key);
	if (!m)
		throw new DelegatedRequestRejectedError("INVALID_IDEMPOTENCY_KEY", 400);
	const h = m[1] as string;
	const id = `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
	if (id[14] !== "4" || !"89ab".includes(id[19] as string)) {
		throw new DelegatedRequestRejectedError("INVALID_IDEMPOTENCY_KEY", 400);
	}
	return id;
}

export async function forwardDelegatedConnect<
	S extends DescService = typeof SocialAppService,
>(
	request: Request,
	source: DelegatedConnectSpec<S> | (() => DelegatedConnectSpec<S>),
): Promise<Response> {
	let spec: DelegatedConnectSpec<S>;
	let credentials: DelegatedCredentials;
	let call: DelegatedConnectCall<S>;
	try {
		assertWorkspaceHost(request);
		spec = typeof source === "function" ? source() : source;
		assertDelegatedBrowserRequest(request);
		credentials = readCredentials(request);
		const search = buildQuery(request, spec.query ?? []);
		const json =
			spec.method === "GET" ? undefined : await readJsonBody(request);
		call = spec.build({
			json,
			query: new URLSearchParams(
				search.startsWith("?") ? search.slice(1) : search,
			),
			requestId: requestIdFromIdempotencyKey(readIdempotencyKey(request)),
		});
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) return rejection(error);
		throw error;
	}

	try {
		const result = await callDelegatedConnect<S>({
			service: spec.service,
			call,
			timeout: spec.timeout,
			credentials,
			visitorIp: getVisitorIp(request),
		});
		return respond(result);
	} catch (error) {
		if (error instanceof DelegatedUpstreamUnavailableError) {
			return delegatedJson(
				{ code: UPSTREAM_FAILURE },
				error.timedOut ? 504 : 502,
			);
		}
		throw error;
	}
}

const DELEGATED_RPC_SERVICES: ReadonlyMap<string, DescService> = new Map<
	string,
	DescService
>([
	[SellerCatalogAppService.typeName, SellerCatalogAppService],
	[SellerAppService.typeName, SellerAppService],
	[DelegationAdminService.typeName, DelegationAdminService],
]);

const DELEGATED_RPC_METHOD_ALLOWLIST: ReadonlyMap<
	string,
	ReadonlySet<string>
> = new Map([
	[SellerAppService.typeName, new Set(["GetMyStore"])],
	[
		DelegationAdminService.typeName,
		new Set(["GetSession", "EndSession", "GetSessionSummary"]),
	],
]);

const DELEGATED_RPC_BATCH = new Set(["BatchArchiveProducts"]);

const RPC_BODY_MAX_BYTES = 1 << 20;

const RPC_CONTENT_TYPE = /^application\/(?:json|proto)(?:\s*;.*)?$/i;

export async function forwardDelegatedRpc(
	request: Request,
	target: { service: string; method: string },
): Promise<Response> {
	let credentials: DelegatedCredentials;
	let body: ArrayBuffer;
	let contentType: string;
	try {
		assertWorkspaceHost(request);
		assertDelegatedBrowserRequest(request);
		const service = DELEGATED_RPC_SERVICES.get(target.service);
		const allowed = DELEGATED_RPC_METHOD_ALLOWLIST.get(target.service);
		if (
			!service?.methods.some((m) => m.name === target.method) ||
			(allowed !== undefined && !allowed.has(target.method))
		) {
			throw new DelegatedRequestRejectedError("INVALID_PATH_PARAM", 404);
		}
		credentials = readCredentials(request);
		contentType = request.headers.get("content-type") ?? "";
		if (!RPC_CONTENT_TYPE.test(contentType)) {
			throw new DelegatedRequestRejectedError("INVALID_BODY", 415);
		}
		const declared = request.headers.get("content-length");
		if (declared !== null && Number(declared) > RPC_BODY_MAX_BYTES) {
			throw new DelegatedRequestRejectedError("INVALID_BODY", 413);
		}
		body = await request.arrayBuffer();
		if (body.byteLength > RPC_BODY_MAX_BYTES) {
			throw new DelegatedRequestRejectedError("INVALID_BODY", 413);
		}
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) return rejection(error);
		throw error;
	}
	try {
		const upstream = await callDelegatedRpc({
			procedure: `/${target.service}/${target.method}`,
			timeout: DELEGATED_RPC_BATCH.has(target.method) ? "batch" : "mutation",
			credentials,
			visitorIp: getVisitorIp(request),
			contentType,
			protocolVersion: request.headers.get("connect-protocol-version"),
			acceptLanguage: request.headers.get("accept-language"),
			clientTimeoutMs: parseTimeoutHeader(
				request.headers.get("connect-timeout-ms"),
			),
			body,
		});
		return rpcResponse(upstream);
	} catch (error) {
		if (error instanceof DelegatedUpstreamUnavailableError) {
			return delegatedJson(
				{ code: UPSTREAM_FAILURE },
				error.timedOut ? 504 : 502,
			);
		}
		throw error;
	}
}

function parseTimeoutHeader(value: string | null): number | null {
	if (value === null || !/^\d{1,10}$/.test(value)) return null;
	return Number(value);
}

function rpcResponse(upstream: Response): Response {
	if (upstream.status >= 300 && upstream.status <= 399) {
		return delegatedJson({ code: UPSTREAM_FAILURE }, 502);
	}
	const headers = new Headers({
		"Cache-Control": "private, no-store",
		"X-Content-Type-Options": "nosniff",
	});
	for (const name of ["content-type", "retry-after"] as const) {
		const value = upstream.headers.get(name);
		if (value !== null) headers.set(name, value);
	}
	return new Response(upstream.status === 204 ? null : upstream.body, {
		status: upstream.status,
		headers,
	});
}
