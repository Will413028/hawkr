import type { DescService } from "@bufbuild/protobuf";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { SellerCatalogAppService } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { MediaAppService } from "@hawkr/api/gen/hawkr/media/v1alpha1/media_pb";
import { OrderingAppService } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { SellerAppService } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { SocialAppService } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
import {
	DELEGATED_SESSION_HEADER,
	isDelegatedSessionId,
} from "@/lib/api/delegated-session-id";
import { readAdminIdentity } from "@/lib/auth/admin-identity.server";
import { requestHost, servesWorkspace } from "@/lib/config/workspace-host";
import { getVisitorIp } from "@/lib/http/visitor-ip";
import {
	assertDelegatedBrowserRequest,
	DelegatedRequestRejectedError,
} from "./_csrf";
import {
	callDelegatedRpc,
	type DelegatedCredentials,
	DelegatedUpstreamUnavailableError,
	delegatedJson,
	UPSTREAM_FAILURE,
} from "./_upstream";

export { UPSTREAM_FAILURE } from "./_upstream";

function rejection(error: DelegatedRequestRejectedError): Response {
	return delegatedJson({ code: error.code }, error.status);
}

function assertWorkspaceHost(request: Request): void {
	if (!servesWorkspace(requestHost(request))) {
		throw new DelegatedRequestRejectedError("HOST_REJECTED", 404);
	}
}

function readCredentials(request: Request): DelegatedCredentials {
	const identityToken = readAdminIdentity(request.headers);
	if (!identityToken) {
		throw new DelegatedRequestRejectedError("IDENTITY_MISSING", 401);
	}
	const sessionId = request.headers.get(DELEGATED_SESSION_HEADER) ?? "";
	if (!isDelegatedSessionId(sessionId)) {
		throw new DelegatedRequestRejectedError("INVALID_PATH_PARAM", 400);
	}
	return { identityToken, sessionId };
}

const DELEGATED_RPC_SERVICES: ReadonlyMap<string, DescService> = new Map<
	string,
	DescService
>([
	[SellerCatalogAppService.typeName, SellerCatalogAppService],
	[SellerAppService.typeName, SellerAppService],
	[SocialAppService.typeName, SocialAppService],
	[MediaAppService.typeName, MediaAppService],
	[OrderingAppService.typeName, OrderingAppService],
	[DelegationAdminService.typeName, DelegationAdminService],
]);

const DELEGATED_RPC_METHOD_ALLOWLIST: ReadonlyMap<
	string,
	ReadonlySet<string>
> = new Map([
	[SellerAppService.typeName, new Set(["GetMyStore", "UpdateMyStore"])],
	[
		SocialAppService.typeName,
		new Set([
			"CancelPostSchedule",
			"CreatePost",
			"DeletePost",
			"GetMyPost",
			"GetStoreSocialSummary",
			"ListMyPosts",
			"PublishPost",
			"SchedulePost",
			"UnpublishPost",
			"UpdatePost",
		]),
	],
	[
		MediaAppService.typeName,
		new Set(["BeginUpload", "CompleteUpload", "GetUpload"]),
	],
	[
		OrderingAppService.typeName,
		new Set([
			"GetSellerOrder",
			"GetSellerOrderStatusCounts",
			"ListSellerOrders",
			"RevealRecipientContact",
			"ShipOrder",
			"CancelSellerOrder",
			"RefundSellerOrder",
		]),
	],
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
