import {
	clearDelegatedCookieOptions,
	getDelegatedCookieName,
	isDelegatedEndProven,
	serializeDelegatedCookie,
} from "@/features/delegated-operations/server/session";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import {
	assertDelegatedBrowserRequest,
	DelegatedRequestRejectedError,
} from "../../_csrf";
import { numericSegment, readOperationCredential } from "../../_forward";
import {
	callDelegatedUpstream,
	DelegatedUpstreamUnavailableError,
	delegatedJson,
	targetStoreIdOf,
	UPSTREAM_FAILURE,
} from "../../_upstream";

interface EndRequestBody {
	storeId?: unknown;
}

function readTargetStoreId(body: unknown): string {
	if (typeof body !== "object" || body === null) {
		throw new DelegatedRequestRejectedError("INVALID_BODY", 400);
	}
	const storeId = (body as EndRequestBody).storeId;
	if (typeof storeId !== "string") {
		throw new DelegatedRequestRejectedError("INVALID_BODY", 400);
	}
	return numericSegment(storeId);
}

export async function POST(request: Request): Promise<Response> {
	let credential: string | null;
	let expectedStoreId: string;
	try {
		assertDelegatedBrowserRequest(request);
		credential = readOperationCredential(request);
		if (!credential) {
			throw new DelegatedRequestRejectedError("CREDENTIAL_MISSING", 401);
		}
		expectedStoreId = readTargetStoreId(await request.json().catch(() => null));
	} catch (error) {
		if (error instanceof DelegatedRequestRejectedError) {
			return delegatedJson({ code: error.code }, error.status);
		}
		throw error;
	}

	try {
		const current = await callDelegatedUpstream({
			method: "GET",
			path: "/admin/delegated-operations/current",
			timeout: "session",
			credential,
			visitorIp: getVisitorIp(request),
		});
		if (current.ok) {
			const actualStoreId = targetStoreIdOf(current.data);
			if (actualStoreId !== null && actualStoreId !== expectedStoreId) {
				return delegatedJson(
					{ code: "TARGET_MISMATCH", traceId: current.traceId },
					409,
				);
			}
		}

		const ended = await callDelegatedUpstream({
			method: "DELETE",
			path: "/admin/delegated-operations/current",
			timeout: "session",
			credential,
			visitorIp: getVisitorIp(request),
		});
		const proven = isDelegatedEndProven(ended.status, {
			code: ended.code,
			data: ended.data,
		});
		if (!proven) {
			return delegatedJson(
				{
					code: ended.code ?? UPSTREAM_FAILURE,
					traceId: ended.traceId,
				},
				ended.status >= 400 && ended.status <= 599 ? ended.status : 502,
			);
		}

		const body = delegatedJson(
			{ code: 0, data: { ended: true }, traceId: ended.traceId },
			200,
		);
		body.headers.append(
			"Set-Cookie",
			serializeDelegatedCookie(
				getDelegatedCookieName(),
				"",
				clearDelegatedCookieOptions(),
			),
		);
		return body;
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
