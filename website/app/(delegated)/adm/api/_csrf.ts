import { workspaceOrigin } from "@/lib/config/workspace-host";

export type DelegatedRejectionCode =
	| "CSRF_REJECTED"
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

export function assertDelegatedBrowserRequest(request: Request): void {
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
