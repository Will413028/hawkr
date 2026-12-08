import type { DescService } from "@bufbuild/protobuf";
import type { Client } from "@connectrpc/connect";
import type { SocialDelegatedService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import {
	getDelegatedCookieName,
	isSafeOperationCredential,
} from "@/features/delegated-operations/server/session";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import {
	assertDelegatedBrowserRequest,
	DelegatedRequestRejectedError,
	readIdempotencyKey,
} from "./_csrf";
import {
	callDelegatedConnect,
	callDelegatedFile,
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

const ORDER_NO_PATTERN = /^[A-Za-z0-9-]{1,64}$/;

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

export function orderNoSegment(value: string): string {
	return segment(value, ORDER_NO_PATTERN);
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

	query?: readonly string[];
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

export async function forwardDelegated(
	request: Request,

	source: DelegatedForwardSpec | (() => DelegatedForwardSpec),
): Promise<Response> {
	let spec: DelegatedForwardSpec;
	let credential: string | null;
	let idempotencyKey: string | null;
	let query: string;
	let json: unknown;
	try {
		spec = typeof source === "function" ? source() : source;
		assertDelegatedBrowserRequest(request);
		credential = readOperationCredential(request);
		if (!credential) {
			throw new DelegatedRequestRejectedError("CREDENTIAL_MISSING", 401);
		}
		idempotencyKey = readIdempotencyKey(request);
		query = buildQuery(request, spec.query ?? []);
		json = spec.method === "GET" ? undefined : await readJsonBody(request);
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) return rejection(error);
		throw error;
	}

	try {
		return respond(
			await callDelegatedUpstream({
				method: spec.method,
				path: `${spec.path}${query}`,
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

type DelegatedConnectCall<
	S extends DescService = typeof SocialDelegatedService,
> = (
	client: Client<S>,
	options: { headers: Headers; timeoutMs: number },
) => Promise<unknown>;

export interface DelegatedConnectSpec<
	S extends DescService = typeof SocialDelegatedService,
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
	S extends DescService = typeof SocialDelegatedService,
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
