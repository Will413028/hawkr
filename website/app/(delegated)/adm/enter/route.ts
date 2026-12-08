import {
	createDelegatedCookieOptions,
	getDelegatedCookieName,
	isSafeOperationCredential,
	serializeDelegatedCookie,
} from "@/features/delegated-operations/server/session";
import {
	DELEGATION_HANDOFF_INVALID_CODE,
	readDelegatedSessionSummary,
} from "@/features/delegated-operations/state/session";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import {
	callDelegatedUpstream,
	DelegatedUpstreamUnavailableError,
} from "../api/_upstream";

const HANDOFF_CODE_PATTERN = /^dhof_[A-Za-z0-9_-]{43}$/;

const SECURITY_HEADERS: Record<string, string> = {
	"Referrer-Policy": "no-referrer",
	"Cache-Control": "private, no-store",
};

function redirect(location: string, setCookie?: string): Response {
	const headers = new Headers({ ...SECURITY_HEADERS, Location: location });
	if (setCookie) headers.append("Set-Cookie", setCookie);
	return new Response(null, { status: 303, headers });
}

function failure(reason: "handoff_invalid" | "upstream"): Response {
	return redirect(`/adm/unavailable?reason=${reason}`);
}

export async function GET(request: Request): Promise<Response> {
	const code = new URL(request.url).searchParams.get("code") ?? "";
	if (!HANDOFF_CODE_PATTERN.test(code)) return failure("handoff_invalid");

	let result: Awaited<ReturnType<typeof callDelegatedUpstream>>;
	try {
		result = await callDelegatedUpstream({
			method: "POST",
			path: "/admin/delegated-operations/handoff/redeem",
			timeout: "session",
			visitorIp: getVisitorIp(request),
			json: { handoffCode: code },
		});
	} catch (error) {
		if (error instanceof DelegatedUpstreamUnavailableError) {
			return failure("upstream");
		}
		throw error;
	}

	if (!result.ok) {
		return failure(
			result.code === DELEGATION_HANDOFF_INVALID_CODE
				? "handoff_invalid"
				: "upstream",
		);
	}

	const payload =
		typeof result.data === "object" && result.data !== null
			? (result.data as Record<string, unknown>)
			: null;
	const credential = payload?.operationCredential;
	const summary = readDelegatedSessionSummary(payload?.session);
	if (!isSafeOperationCredential(credential) || !summary) {
		return failure("upstream");
	}

	const options = createDelegatedCookieOptions(summary.expiresAt);
	if (!options) return failure("handoff_invalid");

	return redirect(
		`/adm/${encodeURIComponent(summary.target.storeId)}/products`,
		serializeDelegatedCookie(getDelegatedCookieName(), credential, options),
	);
}
