import { type NextRequest, NextResponse } from "next/server";
import {
	buildDelegatedSessionSearch,
	DELEGATED_AUDIT_MAX_PAGE_SIZE,
	isDelegatedSessionId,
	parseDelegatedOperationSessionPage,
} from "@/features/delegated-operations/governance";
import {
	canRenderDelegatedWorkspace,
	deriveDelegatedOperationState,
	isDelegatedOperationPreflightDenied,
	isSameDelegatedOperationSession,
	parseDelegatedOperationPreflight,
	parseDelegatedOperationSessionSummary,
	parseStartDelegatedOperationRequest,
} from "@/features/delegated-operations/model";
import {
	contractViolation,
	invalidRequest,
	ok,
	pickDisplayCodeFilter,
	pickNumericIdFilter,
	pickPositiveInt,
	pickTimestamp,
	transportFailure,
	unauthorized,
	upstreamRejection,
} from "@/features/delegated-operations/server/governance-route";
import {
	buildHandoffLocation,
	isDelegatedHandoffCode,
	isSameOriginSubmission,
	WEB_ORIGIN,
} from "@/features/delegated-operations/server/handoff";
import {
	adminUpstreamFetch,
	DELEGATED_OPERATION_UPSTREAM,
	readUpstreamJson,
	safeUpstreamError,
	unwrapUpstreamData,
} from "@/features/delegated-operations/server/upstream";
import { adminSession } from "@/lib/session";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

type UnknownRecord = Record<string, unknown>;
const MAX_START_REQUEST_BYTES = 16 * 1024;

const REDIRECT_HEADERS: Record<string, string> = {
	"Cache-Control": "no-store",
};

function isRecord(value: unknown): value is UnknownRecord {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isValidOperationIdempotencyKey(value: unknown): value is string {
	return (
		typeof value === "string" &&
		value.length >= 8 &&
		value.length <= 128 &&
		/^[A-Za-z0-9._:-]+$/u.test(value)
	);
}

function redirect(location: string): Response {
	return new Response(null, {
		status: 303,
		headers: { ...REDIRECT_HEADERS, Location: location },
	});
}

interface StartFailure {
	code: string | number;
	storeId: string;
	idempotencyKey?: string;
	traceId?: string;
}

function startFailure(failure: StartFailure): Response {
	const query = new URLSearchParams({
		delegation_error: String(failure.code),
		delegation_store: failure.storeId,
	});
	if (failure.idempotencyKey)
		query.set("delegation_key", failure.idempotencyKey);
	if (failure.traceId) query.set("delegation_trace", failure.traceId);
	return redirect(
		`/admin/merchants/${encodeURIComponent(failure.storeId)}?${query.toString()}`,
	);
}

async function readBoundedForm(
	request: NextRequest,
): Promise<{ value: URLSearchParams | null; tooLarge: boolean }> {
	const declaredLength = request.headers.get("content-length");
	if (
		declaredLength &&
		/^\d+$/u.test(declaredLength) &&
		Number(declaredLength) > MAX_START_REQUEST_BYTES
	) {
		return { value: null, tooLarge: true };
	}
	if (!request.body) return { value: null, tooLarge: false };

	const reader = request.body.getReader();
	const decoder = new TextDecoder();
	let bytes = 0;
	let text = "";
	while (true) {
		const { done, value } = await reader.read();
		if (done) break;
		bytes += value.byteLength;
		if (bytes > MAX_START_REQUEST_BYTES) {
			await reader.cancel();
			return { value: null, tooLarge: true };
		}
		text += decoder.decode(value, { stream: true });
	}
	text += decoder.decode();
	return { value: new URLSearchParams(text), tooLarge: false };
}

function optionalField(form: URLSearchParams, name: string): string | null {
	const raw = form.get(name);
	return raw === null || raw.trim().length === 0 ? null : raw.trim();
}

export async function GET(request: NextRequest) {
	const adminToken = await adminSession.token(request);
	if (!adminToken) return unauthorized();

	const params = request.nextUrl.searchParams;
	const page = pickPositiveInt(params.get("page"), 1);
	const pageSize = pickPositiveInt(params.get("page_size"), 20);
	const actorAdminId = pickNumericIdFilter(params.get("actor_admin_id"));
	const storeId = pickNumericIdFilter(params.get("store_id"));
	const displayCode = pickDisplayCodeFilter(params.get("display_code"));
	const dateFrom = pickTimestamp(params.get("date_from"));
	const dateTo = pickTimestamp(params.get("date_to"));
	if (
		page === null ||
		pageSize === null ||
		pageSize > DELEGATED_AUDIT_MAX_PAGE_SIZE ||
		!actorAdminId.ok ||
		!storeId.ok ||
		!displayCode.ok ||
		!dateFrom.ok ||
		!dateTo.ok
	) {
		return invalidRequest("INVALID_SESSION_QUERY", "工作階段查詢條件不正確");
	}

	const search = buildDelegatedSessionSearch({
		page,
		pageSize,
		actorAdminId: actorAdminId.value,
		storeId: storeId.value,
		displayCode: displayCode.value,
		dateFrom: dateFrom.value,
		dateTo: dateTo.value,
	});

	try {
		const upstream = await adminUpstreamFetch(
			`${DELEGATED_OPERATION_UPSTREAM.sessions}?${search.toString()}`,
			{ adminToken },
		);
		const payload = await readUpstreamJson(upstream);
		if (!upstream.ok) return upstreamRejection(payload, upstream.status);

		const parsed = parseDelegatedOperationSessionPage(
			unwrapUpstreamData(payload),
		);
		if (!parsed) return contractViolation("代行工作階段列表回應無法驗證");
		return ok(parsed);
	} catch (error) {
		return transportFailure(error);
	}
}

export async function POST(request: NextRequest) {
	if (!isSameOriginSubmission(request.headers)) {
		return NextResponse.json(
			{ code: "CROSS_ORIGIN_REJECTED", message: "來源不符" },
			{ status: 403 },
		);
	}

	const adminToken = await adminSession.token(request);
	if (!adminToken) return unauthorized();

	const mediaType = request.headers
		.get("content-type")
		?.split(";", 1)[0]
		.trim()
		.toLowerCase();
	if (mediaType !== "application/x-www-form-urlencoded") {
		return NextResponse.json(
			{ code: "FORM_REQUIRED", message: "代行營運申請必須以表單送出" },
			{ status: 415 },
		);
	}

	const body = await readBoundedForm(request);
	if (body.tooLarge) {
		return NextResponse.json(
			{ code: "REQUEST_TOO_LARGE", message: "代行營運申請內容過大" },
			{ status: 413 },
		);
	}
	const form = body.value;
	if (!form) {
		return NextResponse.json(
			{ code: "INVALID_REQUEST", message: "代行營運申請內容不完整" },
			{ status: 400 },
		);
	}
	const idempotencyKey = form.get("idempotencyKey");
	const ttlRaw = optionalField(form, "ttlSeconds");
	const startRequest = parseStartDelegatedOperationRequest({
		storeId: form.get("storeId"),
		reasonCode: form.get("reasonCode"),
		caseReference: optionalField(form, "caseReference"),
		...(ttlRaw === null ? {} : { ttlSeconds: Number(ttlRaw) }),
	});
	if (!startRequest) {
		return NextResponse.json(
			{ code: "INVALID_REQUEST", message: "代行營運申請內容不完整" },
			{ status: 400 },
		);
	}
	if (!isValidOperationIdempotencyKey(idempotencyKey)) {
		return NextResponse.json(
			{
				code: "IDEMPOTENCY_KEY_REQUIRED",
				message: "建立代行營運工作階段需要有效的 Idempotency-Key",
			},
			{ status: 400 },
		);
	}
	if (!WEB_ORIGIN) {
		return startFailure({
			code: "WEB_ORIGIN_NOT_CONFIGURED",
			storeId: startRequest.storeId,
			idempotencyKey,
		});
	}

	try {
		const preflightUpstream = await adminUpstreamFetch(
			DELEGATED_OPERATION_UPSTREAM.preflight(startRequest.storeId),
			{ adminToken },
		);
		const preflightPayload = await readUpstreamJson(preflightUpstream);
		if (preflightUpstream.status === 404) {
			return startFailure({
				code: "DELEGATED_OPERATION_UNAVAILABLE",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}
		if (!preflightUpstream.ok) {
			const error = safeUpstreamError(preflightPayload);
			return startFailure({
				code: error.code,
				storeId: startRequest.storeId,
				idempotencyKey,
				traceId: error.traceId,
			});
		}
		const preflightData = unwrapUpstreamData(preflightPayload);
		if (isDelegatedOperationPreflightDenied(preflightData)) {
			return startFailure({
				code: "DELEGATED_OPERATION_DENIED",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}
		const preflight = parseDelegatedOperationPreflight(preflightData);
		if (!preflight || preflight.target.storeId !== startRequest.storeId) {
			return startFailure({
				code: "INVALID_DELEGATED_OPERATION_CONTRACT",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}
		const selectedReason = preflight.reasonOptions.find(
			(option) => option.code === startRequest.reasonCode,
		);
		if (!selectedReason) {
			return startFailure({
				code: "DELEGATED_OPERATION_REASON_DENIED",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}
		if (
			selectedReason.caseReferenceRequired === true &&
			!startRequest.caseReference
		) {
			return startFailure({
				code: "CASE_REFERENCE_REQUIRED",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}

		const requestedTtlSeconds = Math.min(
			startRequest.ttlSeconds ?? preflight.ttlSeconds,
			preflight.ttlSeconds,
		);
		const authoritativeStartRequest = {
			...startRequest,
			capabilities: preflight.capabilities,
			ttlSeconds: requestedTtlSeconds,
		};
		const upstream = await adminUpstreamFetch(
			DELEGATED_OPERATION_UPSTREAM.create,
			{
				method: "POST",
				adminToken,
				idempotencyKey,
				body: authoritativeStartRequest,
			},
		);
		const payload = await readUpstreamJson(upstream);
		if (upstream.status === 404) {
			const error = safeUpstreamError(payload);
			return startFailure({
				code:
					typeof error.code === "number"
						? error.code
						: "DELEGATED_OPERATION_UNAVAILABLE",
				storeId: startRequest.storeId,
				idempotencyKey,
				...(error.traceId ? { traceId: error.traceId } : {}),
			});
		}
		if (!upstream.ok) {
			const error = safeUpstreamError(payload);
			return startFailure({
				code: error.code,
				storeId: startRequest.storeId,
				idempotencyKey,
				traceId: error.traceId,
			});
		}

		const data = unwrapUpstreamData(payload);
		const handoffCode = isRecord(data) ? data.handoffCode : null;
		if (
			!isRecord(data) ||
			"operationCredential" in data ||
			(!isDelegatedHandoffCode(handoffCode) &&
				handoffCode !== undefined &&
				handoffCode !== "")
		) {
			return startFailure({
				code: "INVALID_DELEGATED_OPERATION_CONTRACT",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}
		const summary = parseDelegatedOperationSessionSummary(data.session);
		const sessionId = isRecord(data.session) ? data.session.sessionId : null;
		const validationNow = Date.now();
		const state = summary
			? deriveDelegatedOperationState(
					summary,
					startRequest.storeId,
					validationNow,
				)
			: "invalid";
		const onlyPreflightCapabilities = summary?.capabilities.every(
			(capability) => preflight.capabilities.includes(capability),
		);
		const echoedPreflightContext = summary
			? summary.target.storeId === preflight.target.storeId &&
				summary.target.sellerAccountId === preflight.target.sellerAccountId &&
				summary.actor.adminId === preflight.actor.adminId &&
				summary.reason.code === startRequest.reasonCode &&
				summary.caseReference === startRequest.caseReference &&
				Date.parse(summary.expiresAt) - Date.parse(summary.issuedAt) <=
					requestedTtlSeconds * 1000 &&
				Date.parse(summary.expiresAt) - validationNow <=
					requestedTtlSeconds * 1000
			: false;
		if (
			!summary ||
			!isDelegatedSessionId(sessionId) ||
			!canRenderDelegatedWorkspace(state) ||
			!onlyPreflightCapabilities ||
			!echoedPreflightContext
		) {
			return startFailure({
				code: "INVALID_DELEGATED_OPERATION_CONTRACT",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}
		if (!isDelegatedHandoffCode(handoffCode)) {
			return startFailure({
				code: "DELEGATED_OPERATION_ALREADY_REDEEMED",
				storeId: startRequest.storeId,
			});
		}

		const currentUpstream = await adminUpstreamFetch(
			DELEGATED_OPERATION_UPSTREAM.summary(sessionId),
			{
				adminToken,
			},
		);
		const currentPayload = await readUpstreamJson(currentUpstream);
		if (!currentUpstream.ok) {
			return startFailure({
				code: "DELEGATED_OPERATION_RECONCILIATION_FAILED",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}
		const reconciledData = unwrapUpstreamData(currentPayload);
		const reconciledSession = isRecord(reconciledData)
			? reconciledData.session
			: null;
		const currentSummary =
			parseDelegatedOperationSessionSummary(reconciledSession);
		const finalNow = Date.now();
		const finalStartedState = deriveDelegatedOperationState(
			summary,
			startRequest.storeId,
			finalNow,
		);
		const currentState = currentSummary
			? deriveDelegatedOperationState(
					currentSummary,
					startRequest.storeId,
					finalNow,
				)
			: "invalid";
		if (
			!currentSummary ||
			!isRecord(reconciledSession) ||
			reconciledSession.sessionId !== sessionId ||
			!canRenderDelegatedWorkspace(finalStartedState) ||
			!canRenderDelegatedWorkspace(currentState) ||
			!isSameDelegatedOperationSession(summary, currentSummary)
		) {
			return startFailure({
				code: "DELEGATED_OPERATION_RECONCILIATION_MISMATCH",
				storeId: startRequest.storeId,
				idempotencyKey,
			});
		}

		return redirect(buildHandoffLocation(WEB_ORIGIN, handoffCode));
	} catch (error) {
		const timedOut = error instanceof Error && error.name === "AbortError";
		return startFailure({
			code: timedOut ? "UPSTREAM_TIMEOUT" : "UPSTREAM_UNREACHABLE",
			storeId: startRequest.storeId,
			idempotencyKey,
		});
	}
}
