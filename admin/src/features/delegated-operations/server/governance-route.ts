import { NextResponse } from "next/server";
import {
	isDelegatedDisplayCode,
	isDelegatedNumericId,
} from "@/features/delegated-operations/governance";
import { safeUpstreamError } from "./upstream";

export const NO_STORE_HEADERS = { "Cache-Control": "no-store" } as const;

export function unauthorized(): NextResponse {
	return NextResponse.json(
		{ code: 401, message: "Unauthorized" },
		{ status: 401 },
	);
}

export function invalidSessionId(): NextResponse {
	return NextResponse.json(
		{ code: "INVALID_SESSION_ID", message: "工作階段識別碼格式不正確" },
		{ status: 400 },
	);
}

export function invalidRequest(code: string, message: string): NextResponse {
	return NextResponse.json({ code, message }, { status: 400 });
}

export function upstreamRejection(
	payload: unknown,
	status: number,
): NextResponse {
	return NextResponse.json(safeUpstreamError(payload), { status });
}

export function contractViolation(message: string): NextResponse {
	return NextResponse.json(
		{ code: "INVALID_DELEGATED_OPERATION_CONTRACT", message },
		{ status: 502 },
	);
}

export function transportFailure(error: unknown): NextResponse {
	const timedOut = error instanceof Error && error.name === "AbortError";
	return NextResponse.json(
		{
			code: timedOut ? "UPSTREAM_TIMEOUT" : "UPSTREAM_UNREACHABLE",
			message: timedOut ? "代行營運服務回應逾時" : "無法連線至代行營運服務",
		},
		{ status: timedOut ? 504 : 502 },
	);
}

export function ok(data: unknown): NextResponse {
	return NextResponse.json({ code: 0, data }, { headers: NO_STORE_HEADERS });
}

export function pickPositiveInt(
	raw: string | null,
	fallback: number,
): number | null {
	if (raw === null || raw === "") return fallback;
	if (!/^\d{1,6}$/u.test(raw)) return null;
	const parsed = Number(raw);
	return parsed >= 1 ? parsed : null;
}

export function pickTimestamp(raw: string | null): {
	ok: boolean;
	value: string;
} {
	if (raw === null || raw === "") return { ok: true, value: "" };
	return /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,3})?Z$/u.test(raw) &&
		Number.isFinite(Date.parse(raw))
		? { ok: true, value: raw }
		: { ok: false, value: "" };
}

export function pickNumericIdFilter(raw: string | null): {
	ok: boolean;
	value: string;
} {
	if (raw === null || raw === "") return { ok: true, value: "" };
	return isDelegatedNumericId(raw)
		? { ok: true, value: raw }
		: { ok: false, value: "" };
}

export function pickDisplayCodeFilter(raw: string | null): {
	ok: boolean;
	value: string;
} {
	if (raw === null || raw === "") return { ok: true, value: "" };
	return isDelegatedDisplayCode(raw)
		? { ok: true, value: raw }
		: { ok: false, value: "" };
}
