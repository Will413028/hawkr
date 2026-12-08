import type { NextRequest } from "next/server";
import {
	buildDelegatedAllAuditLogSearch,
	DELEGATED_AUDIT_ACTIONS,
	DELEGATED_AUDIT_MAX_PAGE_SIZE,
	DELEGATED_AUDIT_RESOURCE_TYPES,
	DELEGATED_AUDIT_RESULTS,
	type DelegatedAuditAction,
	type DelegatedAuditResourceType,
	type DelegatedAuditResult,
	isDelegatedNumericId,
	parseDelegatedAuditLogPage,
} from "@/features/delegated-operations/governance";
import {
	contractViolation,
	invalidRequest,
	ok,
	pickPositiveInt,
	pickTimestamp,
	transportFailure,
	unauthorized,
	upstreamRejection,
} from "@/features/delegated-operations/server/governance-route";
import {
	adminUpstreamFetch,
	DELEGATED_OPERATION_UPSTREAM,
	readUpstreamJson,
	unwrapUpstreamData,
} from "@/features/delegated-operations/server/upstream";
import { adminSession } from "@/lib/session";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

function pickFilter<T extends string>(
	raw: string | null,
	allowed: readonly T[],
): { ok: boolean; value: T | "" } {
	if (raw === null || raw === "") return { ok: true, value: "" };
	return (allowed as readonly string[]).includes(raw)
		? { ok: true, value: raw as T }
		: { ok: false, value: "" };
}

function pickIdFilter(raw: string | null): { ok: boolean; value: string } {
	if (raw === null || raw === "") return { ok: true, value: "" };
	return isDelegatedNumericId(raw)
		? { ok: true, value: raw }
		: { ok: false, value: "" };
}

export async function GET(request: NextRequest) {
	const adminToken = await adminSession.token(request);
	if (!adminToken) return unauthorized();

	const params = request.nextUrl.searchParams;
	const page = pickPositiveInt(params.get("page"), 1);
	const pageSize = pickPositiveInt(params.get("page_size"), 20);
	const actorAdminId = pickIdFilter(params.get("actor_admin_id"));
	const storeId = pickIdFilter(params.get("store_id"));
	const action = pickFilter<DelegatedAuditAction>(
		params.get("action"),
		DELEGATED_AUDIT_ACTIONS,
	);
	const resourceType = pickFilter<DelegatedAuditResourceType>(
		params.get("resource_type"),
		DELEGATED_AUDIT_RESOURCE_TYPES,
	);
	const result = pickFilter<DelegatedAuditResult>(
		params.get("result"),
		DELEGATED_AUDIT_RESULTS,
	);
	const dateFrom = pickTimestamp(params.get("date_from"));
	const dateTo = pickTimestamp(params.get("date_to"));
	if (
		page === null ||
		pageSize === null ||
		pageSize > DELEGATED_AUDIT_MAX_PAGE_SIZE ||
		!actorAdminId.ok ||
		!storeId.ok ||
		!action.ok ||
		!resourceType.ok ||
		!result.ok ||
		!dateFrom.ok ||
		!dateTo.ok
	) {
		return invalidRequest("INVALID_AUDIT_QUERY", "稽核查詢條件不正確");
	}

	const search = buildDelegatedAllAuditLogSearch({
		page,
		pageSize,
		actorAdminId: actorAdminId.value,
		storeId: storeId.value,
		action: action.value,
		resourceType: resourceType.value,
		result: result.value,
		dateFrom: dateFrom.value,
		dateTo: dateTo.value,
	});

	try {
		const upstream = await adminUpstreamFetch(
			`${DELEGATED_OPERATION_UPSTREAM.allAuditLogs}?${search.toString()}`,
			{ adminToken },
		);
		const payload = await readUpstreamJson(upstream);
		if (!upstream.ok) return upstreamRejection(payload, upstream.status);

		const parsed = parseDelegatedAuditLogPage(unwrapUpstreamData(payload));
		if (!parsed) return contractViolation("代行稽核紀錄回應無法驗證");
		return ok(parsed);
	} catch (error) {
		return transportFailure(error);
	}
}
