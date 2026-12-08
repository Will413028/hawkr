import type { NextRequest } from "next/server";
import { parseDelegationCapabilityCatalog } from "@/features/delegated-operations/authorization";
import {
	contractViolation,
	ok,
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

export async function GET(request: NextRequest) {
	const adminToken = await adminSession.token(request);
	if (!adminToken) return unauthorized();

	try {
		const upstream = await adminUpstreamFetch(
			DELEGATED_OPERATION_UPSTREAM.capabilities,
			{ adminToken },
		);
		const payload = await readUpstreamJson(upstream);
		if (!upstream.ok) return upstreamRejection(payload, upstream.status);

		const parsed = parseDelegationCapabilityCatalog(
			unwrapUpstreamData(payload),
		);
		if (!parsed) return contractViolation("代行能力目錄回應無法驗證");
		return ok(parsed);
	} catch (error) {
		return transportFailure(error);
	}
}
