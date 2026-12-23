import { workspaceOrigin } from "@/lib/config/workspace-host";

const RESERVED_EXACT = new Set([
	"x-delegation-session",
	"x-hk-origin-auth",
	"x-account-id",
	"x-account-type",
	"x-admin-actor-id",
	"x-delegated-store-id",
	"x-impersonated-user-id",
	"x-delegation-session-id",
	"x-delegation-capability",
	"x-delegation-audit-id",
	"x-acting-store-id",
]);

const RESERVED_PREFIXES = ["x-hk-operation-", "x-delegated-operation-"];

export type DelegatedRejectionCode =
	| "CSRF_REJECTED"
	| "RESERVED_HEADER"
	| "IDENTITY_MISSING"
	| "INVALID_PATH_PARAM"
	| "INVALID_BODY"
	| "HOST_REJECTED";

export class DelegatedRequestRejectedError extends Error {
	readonly code: DelegatedRejectionCode;
	readonly status: number;

	constructor(code: DelegatedRejectionCode, status: number) {
		super(`delegated request rejected (${code})`);
		this.name = "DelegatedRequestRejectedError";
		this.code = code;
		this.status = status;
	}
}

function isReservedHeader(name: string): boolean {
	const lower = name.toLowerCase();
	return (
		RESERVED_EXACT.has(lower) ||
		RESERVED_PREFIXES.some((prefix) => lower.startsWith(prefix))
	);
}

function isLocalDevelopmentOrigin(origin: string): boolean {
	if (process.env.NODE_ENV === "production") return false;
	let hostname: string;
	let protocol: string;
	try {
		const url = new URL(origin);
		hostname = url.hostname.toLowerCase();
		protocol = url.protocol;
	} catch {
		return false;
	}
	if (protocol !== "http:" && protocol !== "https:") return false;
	return (
		hostname === "localhost" || hostname === "127.0.0.1" || hostname === "[::1]"
	);
}

export function assertSameOriginMutation(request: Request): void {
	if (request.method === "GET" || request.method === "HEAD") return;
	if (request.headers.get("x-requested-with") !== "XMLHttpRequest") {
		throw new DelegatedRequestRejectedError("CSRF_REJECTED", 403);
	}
	const origin = request.headers.get("origin");
	if (!origin) throw new DelegatedRequestRejectedError("CSRF_REJECTED", 403);
	if (origin !== workspaceOrigin() && !isLocalDevelopmentOrigin(origin)) {
		throw new DelegatedRequestRejectedError("CSRF_REJECTED", 403);
	}
}

export function assertNoReservedHeaders(request: Request): void {
	for (const [name] of request.headers) {
		if (isReservedHeader(name)) {
			throw new DelegatedRequestRejectedError("RESERVED_HEADER", 400);
		}
	}
}

export function assertDelegatedBrowserRequest(request: Request): void {
	assertNoReservedHeaders(request);
	assertSameOriginMutation(request);
}
