import type { NextRequest, NextResponse } from "next/server";
import {
	DELEGATION_AUTHORIZATION_SOURCES,
	DELEGATION_REASON_MAX_LENGTH,
	DELEGATION_SOURCE_REFERENCE_MAX_LENGTH,
	DELEGATION_SOURCE_REFERENCE_MIN_LENGTH,
} from "../authorization";
import { hasAsciiControlCharacters, isSafeOpaqueId } from "../policy";
import { invalidRequest } from "./governance-route";

export const MAX_AUTHORIZATION_REQUEST_BYTES = 8 * 1024;

const EFFECTIVE_UNTIL_RE = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/u;

const IDEMPOTENCY_KEY_RE = /^[A-Za-z0-9._:-]{8,128}$/u;

export interface DelegationAuthorizationScopeBody {
	source: string;
	sourceReference: string;
	grantedCapabilities: string[];
	effectiveUntil: string | null;
	operationReason: string;
}

export function isValidAuthorizationIdempotencyKey(
	value: unknown,
): value is string {
	return typeof value === "string" && IDEMPOTENCY_KEY_RE.test(value);
}

export function isRequestTooLarge(request: NextRequest): boolean {
	const declared = request.headers.get("content-length");
	return (
		!!declared &&
		/^\d+$/u.test(declared) &&
		Number(declared) > MAX_AUTHORIZATION_REQUEST_BYTES
	);
}

function isRecord(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function parseCapabilities(value: unknown): string[] | null {
	if (!Array.isArray(value) || value.length === 0) return null;
	const seen = new Set<string>();
	for (const raw of value) {
		if (
			typeof raw !== "string" ||
			raw.length === 0 ||
			raw.length > 64 ||
			hasAsciiControlCharacters(raw) ||
			seen.has(raw)
		) {
			return null;
		}
		seen.add(raw);
	}
	return [...seen];
}

export function parseAuthorizationScopeBody(
	body: unknown,
):
	| { ok: true; value: DelegationAuthorizationScopeBody }
	| { ok: false; response: NextResponse } {
	if (!isRecord(body)) {
		return {
			ok: false,
			response: invalidRequest("INVALID_REQUEST", "授權設定內容不完整"),
		};
	}
	const source = body.source;
	if (
		typeof source !== "string" ||
		!(DELEGATION_AUTHORIZATION_SOURCES as readonly string[]).includes(source)
	) {
		return {
			ok: false,
			response: invalidRequest(
				"INVALID_AUTHORIZATION_SOURCE",
				"授權依據必須是合作合約、工單或平台政策",
			),
		};
	}
	const sourceReference =
		typeof body.sourceReference === "string" ? body.sourceReference.trim() : "";
	const referenceLength = [...sourceReference].length;
	if (
		referenceLength < DELEGATION_SOURCE_REFERENCE_MIN_LENGTH ||
		referenceLength > DELEGATION_SOURCE_REFERENCE_MAX_LENGTH ||
		hasAsciiControlCharacters(sourceReference) ||
		!/\d/u.test(sourceReference)
	) {
		return {
			ok: false,
			response: invalidRequest(
				"INVALID_SOURCE_REFERENCE",
				"依據編號必須為 4–200 字且至少含一個數字",
			),
		};
	}
	const grantedCapabilities = parseCapabilities(body.grantedCapabilities);
	if (!grantedCapabilities) {
		return {
			ok: false,
			response: invalidRequest(
				"INVALID_CAPABILITIES",
				"授權範圍必須至少包含一項能力且不得重複",
			),
		};
	}
	const rawUntil = body.effectiveUntil;
	if (
		rawUntil !== null &&
		rawUntil !== undefined &&
		(typeof rawUntil !== "string" || !EFFECTIVE_UNTIL_RE.test(rawUntil))
	) {
		return {
			ok: false,
			response: invalidRequest(
				"INVALID_EFFECTIVE_UNTIL",
				"到期時間必須為 ISO 8601 UTC 秒精度，無期限請送 null",
			),
		};
	}
	const operationReason =
		typeof body.operationReason === "string" ? body.operationReason.trim() : "";
	const reasonLength = [...operationReason].length;
	if (
		reasonLength < 1 ||
		reasonLength > DELEGATION_REASON_MAX_LENGTH ||
		hasAsciiControlCharacters(operationReason)
	) {
		return {
			ok: false,
			response: invalidRequest(
				"OPERATION_REASON_REQUIRED",
				"請填寫 1–200 字的操作理由",
			),
		};
	}
	return {
		ok: true,
		value: {
			source,
			sourceReference,
			grantedCapabilities,
			effectiveUntil: typeof rawUntil === "string" ? rawUntil : null,
			operationReason,
		},
	};
}

export function isAuthorizationStoreId(value: unknown): value is string {
	return isSafeOpaqueId(value);
}
