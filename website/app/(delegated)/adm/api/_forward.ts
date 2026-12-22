import type { DescService } from "@bufbuild/protobuf";
import type { Client } from "@connectrpc/connect";
import { SellerCatalogAppService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import type { SocialAppService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import {
	getDelegatedCookieName,
	isSafeOperationCredential,
} from "@/features/delegated-operations/server/session";
import { DELEGATED_STORE_HEADER } from "@/lib/connect/transport";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import {
	assertDelegatedBrowserRequest,
	DelegatedRequestRejectedError,
	readIdempotencyKey,
} from "./_csrf";
import {
	assertDelegatedTarget,
	callDelegatedConnect,
	callDelegatedFile,
	callDelegatedRpc,
	callDelegatedUpstream,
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

const SECURE_UPLOAD_TOKEN_PATTERN = /^[A-Za-z0-9_-]{16,128}$/;
const CHUNK_INDEX_PATTERN = /^(?:0|[1-9]\d{0,5})$/;

const SECURE_CHUNK_MAX_BYTES = 4 << 20;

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

export function secureUploadTokenSegment(value: string): string {
	return segment(value, SECURE_UPLOAD_TOKEN_PATTERN);
}

export function chunkIndexSegment(value: string): string {
	return segment(value, CHUNK_INDEX_PATTERN);
}

export function readOperationCredential(request: Request): string | null {
	const header = request.headers.get("cookie");
	if (!header) return null;
	const name = getDelegatedCookieName();
	for (const pair of header.split(";")) {
		const eq = pair.indexOf("=");
		if (eq === -1) continue;
		if (pair.slice(0, eq).trim() !== name) continue;
		const value = pair.slice(eq + 1).trim();
		return isSafeOperationCredential(value) ? value : null;
	}
	return null;
}

export interface DelegatedForwardSpec {
	method: "GET" | "POST" | "PATCH" | "DELETE";

	path: string;

	timeout: DelegatedUpstreamTimeout;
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

export function refuseDelegatedWrite(request: Request): Response {
	try {
		assertDelegatedBrowserRequest(request);
		if (!readOperationCredential(request)) {
			throw new DelegatedRequestRejectedError("CREDENTIAL_MISSING", 401);
		}
		readIdempotencyKey(request);
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) return rejection(error);
		throw error;
	}
	return delegatedJson({ code: 503 }, 503);
}

export async function forwardDelegated(
	request: Request,

	source: DelegatedForwardSpec | (() => DelegatedForwardSpec),
): Promise<Response> {
	let spec: DelegatedForwardSpec;
	let credential: string | null;
	let idempotencyKey: string | null;
	let json: unknown;
	try {
		spec = typeof source === "function" ? source() : source;
		assertDelegatedBrowserRequest(request);
		credential = readOperationCredential(request);
		if (!credential) {
			throw new DelegatedRequestRejectedError("CREDENTIAL_MISSING", 401);
		}
		idempotencyKey = readIdempotencyKey(request);
		buildQuery(request, []);
		json = spec.method === "GET" ? undefined : await readJsonBody(request);
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) return rejection(error);
		throw error;
	}

	try {
		return respond(
			await callDelegatedUpstream({
				method: spec.method,
				path: spec.path,
				timeout: spec.timeout,
				credential,
				idempotencyKey,
				visitorIp: getVisitorIp(request),
				json,
			}),
		);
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

	storeId?: string;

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
	let credential: string | null;
	let call: DelegatedConnectCall<S>;
	try {
		spec = typeof source === "function" ? source() : source;
		assertDelegatedBrowserRequest(request);
		credential = readOperationCredential(request);
		if (!credential) {
			throw new DelegatedRequestRejectedError("CREDENTIAL_MISSING", 401);
		}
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
			credential,
			storeId: spec.storeId,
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

export interface DelegatedFileSpec {
	method: "GET" | "PUT";

	path: string;
}

const FILE_RESPONSE_HEADERS = [
	"content-type",
	"content-disposition",
	"hawkr-next-index",
	"retry-after",
] as const;

function fileResponse(upstream: Response): Response {
	const headers = new Headers({
		"Cache-Control": "private, no-store",
		"X-Content-Type-Options": "nosniff",
	});
	const ok = upstream.status >= 200 && upstream.status <= 299;
	for (const name of FILE_RESPONSE_HEADERS) {
		if (!ok && (name === "content-type" || name === "content-disposition")) {
			continue;
		}
		const value = upstream.headers.get(name);
		if (value !== null) headers.set(name, value);
	}
	if (upstream.status >= 300 && upstream.status <= 399) {
		return delegatedJson({ code: UPSTREAM_FAILURE }, 502);
	}
	return new Response(ok && upstream.status !== 204 ? upstream.body : null, {
		status: upstream.status,
		headers,
	});
}

export async function forwardDelegatedFile(
	request: Request,
	source: DelegatedFileSpec | (() => DelegatedFileSpec),
): Promise<Response> {
	let spec: DelegatedFileSpec;
	let credential: string | null;
	let body: ArrayBuffer | undefined;
	try {
		spec = typeof source === "function" ? source() : source;
		assertDelegatedBrowserRequest(request);
		credential = readOperationCredential(request);
		if (!credential) {
			throw new DelegatedRequestRejectedError("CREDENTIAL_MISSING", 401);
		}
		if (spec.method === "PUT") {
			const declared = request.headers.get("content-length");
			if (declared === null || !/^\d{1,10}$/.test(declared)) {
				throw new DelegatedRequestRejectedError("INVALID_BODY", 411);
			}
			if (Number(declared) > SECURE_CHUNK_MAX_BYTES) {
				throw new DelegatedRequestRejectedError("INVALID_BODY", 413);
			}
			body = await request.arrayBuffer();
			if (body.byteLength !== Number(declared)) {
				throw new DelegatedRequestRejectedError("INVALID_BODY", 400);
			}
		}
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) return rejection(error);
		throw error;
	}
	try {
		return fileResponse(
			await callDelegatedFile({
				method: spec.method,
				path: spec.path,
				timeout: "file",
				credential,
				visitorIp: getVisitorIp(request),
				body,
			}),
		);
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
]);

const DELEGATED_RPC_METHOD_ALLOWLIST: ReadonlyMap<
	string,
	ReadonlySet<string>
> = new Map([[SellerAppService.typeName, new Set(["GetMyStore"])]]);

const DELEGATED_RPC_BATCH = new Set(["BatchArchiveProducts"]);

const RPC_BODY_MAX_BYTES = 1 << 20;

const RPC_CONTENT_TYPE = /^application\/(?:json|proto)(?:\s*;.*)?$/i;

export async function forwardDelegatedRpc(
	request: Request,
	target: { service: string; method: string },
): Promise<Response> {
	let credential: string | null;
	let body: ArrayBuffer;
	let contentType: string;
	let storeId: string;
	try {
		assertDelegatedBrowserRequest(request);
		const service = DELEGATED_RPC_SERVICES.get(target.service);
		const allowed = DELEGATED_RPC_METHOD_ALLOWLIST.get(target.service);
		if (
			!service?.methods.some((m) => m.name === target.method) ||
			(allowed !== undefined && !allowed.has(target.method))
		) {
			throw new DelegatedRequestRejectedError("INVALID_PATH_PARAM", 404);
		}
		credential = readOperationCredential(request);
		if (!credential) {
			throw new DelegatedRequestRejectedError("CREDENTIAL_MISSING", 401);
		}
		storeId = numericSegment(request.headers.get(DELEGATED_STORE_HEADER) ?? "");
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
		const mismatch = await assertDelegatedTarget({
			credential,
			storeId,
			visitorIp: getVisitorIp(request),
		});
		if (mismatch) return respond(mismatch);
		const upstream = await callDelegatedRpc({
			procedure: `/${target.service}/${target.method}`,
			timeout: DELEGATED_RPC_BATCH.has(target.method) ? "batch" : "mutation",
			credential,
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
