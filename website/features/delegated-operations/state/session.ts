import type { DelegationCapability } from "@/lib/seller-data/scope";

export type DelegatedCapability = DelegationCapability;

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
	| "signed_out"
	| "invalid";

export const DELEGATED_OPERATION_MAX_TTL_SECONDS = 30 * 60;
export const DELEGATED_OPERATION_EXPIRING_SECONDS = 5 * 60;
export const DELEGATED_OPERATION_CLOCK_SKEW_SECONDS = 60;

export interface DelegatedIdentity {
	sessionId: string;
	adminId: string;
	storeId: string;
	issuedAt: string;
	revision: number;
}

export const DELEGATED_PENDING_IDENTITY: DelegatedIdentity = {
	sessionId: "",
	adminId: "",
	storeId: "",
	issuedAt: "",
	revision: -1,
};

export function delegatedIdentityOf(
	summary: DelegatedSessionSummary,
): DelegatedIdentity {
	return {
		sessionId: summary.sessionId,
		adminId: summary.actor.adminId,
		storeId: summary.target.storeId,
		issuedAt: summary.issuedAt,
		revision: summary.revision,
	};
}

export function delegatedIdentityKey(identity: DelegatedIdentity): string {
	return [
		identity.sessionId,
		identity.adminId,
		identity.storeId,
		identity.issuedAt,
		String(identity.revision),
	].join(":");
}

export function deriveDelegatedSessionState(
	summary: DelegatedSessionSummary,
	now: number | Date = Date.now(),
): DelegatedSessionState {
	if (!summary.sessionId) return "invalid";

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
]);

export function resolveDelegatedSessionState(input: {
	summary: DelegatedSessionSummary | null;

	failed: boolean;

	signedOut: boolean;
	now: number | Date;
}): DelegatedSessionState {
	const { summary, failed, signedOut, now } = input;
	const derived = summary ? deriveDelegatedSessionState(summary, now) : null;
	if (failed) {
		if (signedOut) return "signed_out";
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
