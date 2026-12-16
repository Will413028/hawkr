export type DelegatedCapability = string;

export interface DelegatedSessionTarget {
	storeId: string;

	sellerAccountId: string;
	storeName: string;
}

export interface DelegatedSessionActor {
	adminId: string;
	displayName: string;
}

export interface DelegatedSessionReason {
	code: string;
	label: string;
	caseReferenceRequired?: boolean;
}

export type DelegatedSessionStatus = "active" | "expired" | "revoked";

export interface DelegatedSessionSummary {
	sessionId: string;

	displayCode: string;
	target: DelegatedSessionTarget;
	actor: DelegatedSessionActor;
	reason: DelegatedSessionReason;
	caseReference: string | null;
	capabilities: DelegatedCapability[];
	issuedAt: string;
	expiresAt: string;
	status: DelegatedSessionStatus;

	revision: number;
}

export type DelegatedSessionState =
	| "active"
	| "expiring"
	| "expired"
	| "revoked"
	| "end_unknown"
	| "target_mismatch"
	| "invalid";

export const DELEGATED_OPERATION_MAX_TTL_SECONDS = 30 * 60;
export const DELEGATED_OPERATION_EXPIRING_SECONDS = 5 * 60;
export const DELEGATED_OPERATION_CLOCK_SKEW_SECONDS = 60;

export const DELEGATED_TERMINAL_BIZ_CODES: Record<
	number,
	DelegatedSessionState
> = {
	9270: "expired",
	9271: "revoked",
	9272: "revoked",
};

export const DELEGATION_HANDOFF_INVALID_CODE = 9282;

type UnknownRecord = Record<string, unknown>;

function isRecord(value: unknown): value is UnknownRecord {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}

function nonEmptyString(value: unknown): string | null {
	return typeof value === "string" && value.length > 0 ? value : null;
}

export function readDelegatedSessionSummary(
	value: unknown,
): DelegatedSessionSummary | null {
	if (!isRecord(value)) return null;
	const target = isRecord(value.target) ? value.target : null;
	const actor = isRecord(value.actor) ? value.actor : null;
	const reason = isRecord(value.reason) ? value.reason : null;
	const storeId = nonEmptyString(target?.storeId);
	const storeName = nonEmptyString(target?.storeName);
	const adminId = nonEmptyString(actor?.adminId);
	const issuedAt = nonEmptyString(value.issuedAt);
	const expiresAt = nonEmptyString(value.expiresAt);
	const status = value.status;
	if (
		!target ||
		!actor ||
		!reason ||
		!storeId ||
		!storeName ||
		!adminId ||
		!issuedAt ||
		!expiresAt ||
		!Array.isArray(value.capabilities) ||
		(status !== "active" && status !== "expired" && status !== "revoked") ||
		!Number.isSafeInteger(value.revision) ||
		(value.revision as number) < 0
	) {
		return null;
	}
	return {
		sessionId: nonEmptyString(value.sessionId) ?? "",
		displayCode: nonEmptyString(value.displayCode) ?? "",
		target: {
			storeId,
			sellerAccountId: nonEmptyString(target.sellerAccountId) ?? "",
			storeName,
		},
		actor: {
			adminId,
			displayName: nonEmptyString(actor.displayName) ?? "",
		},
		reason: {
			code: nonEmptyString(reason.code) ?? "",
			label: nonEmptyString(reason.label) ?? "",
			...(typeof reason.caseReferenceRequired === "boolean"
				? { caseReferenceRequired: reason.caseReferenceRequired }
				: {}),
		},
		caseReference: nonEmptyString(value.caseReference),
		capabilities: value.capabilities.filter(
			(capability): capability is string => typeof capability === "string",
		),
		issuedAt,
		expiresAt,
		status,
		revision: value.revision as number,
	};
}

export interface DelegatedIdentity {
	adminId: string;
	storeId: string;
	issuedAt: string;
	revision: number;
}

export const DELEGATED_PENDING_IDENTITY: DelegatedIdentity = {
	adminId: "",
	storeId: "",
	issuedAt: "",
	revision: -1,
};

export function delegatedIdentityOf(
	summary: DelegatedSessionSummary,
): DelegatedIdentity {
	return {
		adminId: summary.actor.adminId,
		storeId: summary.target.storeId,
		issuedAt: summary.issuedAt,
		revision: summary.revision,
	};
}

export function delegatedIdentityKey(identity: DelegatedIdentity): string {
	return [
		identity.adminId,
		identity.storeId,
		identity.issuedAt,
		String(identity.revision),
	].join(":");
}

export function deriveDelegatedSessionState(
	summary: DelegatedSessionSummary,
	expectedStoreId: string,
	now: number | Date = Date.now(),
): DelegatedSessionState {
	if (!expectedStoreId || !summary.target.storeId) return "invalid";
	if (summary.target.storeId !== expectedStoreId) return "target_mismatch";

	const expiresAt = Date.parse(summary.expiresAt);
	const issuedAt = Date.parse(summary.issuedAt);
	const nowEpoch = now instanceof Date ? now.getTime() : now;
	const lifetimeMs = expiresAt - issuedAt;
	if (
		!Number.isFinite(expiresAt) ||
		!Number.isFinite(issuedAt) ||
		!Number.isFinite(nowEpoch) ||
		lifetimeMs <= 0 ||
		lifetimeMs > DELEGATED_OPERATION_MAX_TTL_SECONDS * 1000 ||
		issuedAt > nowEpoch + DELEGATED_OPERATION_CLOCK_SKEW_SECONDS * 1000
	) {
		return "invalid";
	}
	if (summary.status === "revoked") return "revoked";
	if (summary.status === "expired" || expiresAt <= nowEpoch) return "expired";
	if (summary.status !== "active") return "invalid";
	if (expiresAt - nowEpoch <= DELEGATED_OPERATION_EXPIRING_SECONDS * 1000) {
		return "expiring";
	}
	return "active";
}

export function canRenderDelegatedWorkspace(
	state: DelegatedSessionState,
): boolean {
	return state === "active" || state === "expiring";
}

const DELEGATED_SETTLED_STATES: ReadonlySet<DelegatedSessionState> = new Set([
	"expired",
	"revoked",
	"target_mismatch",
]);

export function resolveDelegatedSessionState(input: {
	summary: DelegatedSessionSummary | null;

	failed: boolean;

	failureCode: number | string | null;
	expectedStoreId: string;
	now: number | Date;
}): DelegatedSessionState {
	const { summary, failed, failureCode, expectedStoreId, now } = input;
	const derived = summary
		? deriveDelegatedSessionState(summary, expectedStoreId, now)
		: null;
	if (failed) {
		const terminal =
			typeof failureCode === "number"
				? DELEGATED_TERMINAL_BIZ_CODES[failureCode]
				: undefined;
		if (terminal) return terminal;
		if (derived && DELEGATED_SETTLED_STATES.has(derived)) return derived;
		return "invalid";
	}
	return derived ?? "invalid";
}

export function delegatedAuditUrl(
	admOrigin: string,
	sessionId: string | null | undefined,
): string {
	const base = `${admOrigin}/admin/delegated-operations`;
	return sessionId ? `${base}/${encodeURIComponent(sessionId)}` : base;
}

export function delegatedAnomalyUrl(
	admOrigin: string,
	handoff: {
		storeId: string | null | undefined;
		orderNo: string | null | undefined;
		status?: string | null;
	},
): string {
	const query = new URLSearchParams({ tab: "orders" });
	if (handoff.storeId) query.set("store_id", handoff.storeId);
	if (handoff.orderNo) query.set("order_no", handoff.orderNo);
	if (handoff.status) query.set("status", handoff.status);
	return `${admOrigin}/admin/anomalies?${query.toString()}`;
}

export function formatRemainingDuration(
	expiresAt: string,
	now: number | Date = Date.now(),
): string {
	const expiryEpoch = Date.parse(expiresAt);
	const nowEpoch = now instanceof Date ? now.getTime() : now;
	if (!Number.isFinite(expiryEpoch) || !Number.isFinite(nowEpoch)) {
		return "--:--";
	}
	const remainingSeconds = Math.max(
		0,
		Math.ceil((expiryEpoch - nowEpoch) / 1000),
	);
	const minutes = Math.floor(remainingSeconds / 60);
	const seconds = remainingSeconds % 60;
	return `${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`;
}
