import { timestampDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError, createClient } from "@connectrpc/connect";
import {
	DelegationAdminService,
	type Session,
	type SessionSummary,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	type AuditAction,
	Capability,
	DelegationReason,
	DelegationStatus,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { pageSessionId } from "@/lib/api/delegated-session-id";
import { delegatedTransport } from "@/lib/connect/transport";
import type {
	DelegatedSessionStatus,
	DelegatedSessionSummary,
} from "./session";

export const DELEGATED_QUERY_ROOT = ["delegated"] as const;

export const DELEGATED_SESSION_QUERY_KEY = [
	"delegated",
	"session",
	"current",
] as const;

export interface DelegatedActionCount {
	action: AuditAction;
	succeededCount: number;
}

export interface DelegatedEndSummary {
	durationSeconds: number;
	operationCount: number;
	actionCounts: DelegatedActionCount[];
}

export class DelegatedSessionError extends Error {
	readonly signedOut: boolean;

	constructor(reason: string, signedOut = false) {
		super(`delegated session request failed (${reason})`);
		this.name = "DelegatedSessionError";
		this.signedOut = signedOut;
	}
}

const STATUS: Partial<Record<DelegationStatus, DelegatedSessionStatus>> = {
	[DelegationStatus.ACTIVE]: "active",
	[DelegationStatus.EXPIRED]: "expired",
	[DelegationStatus.REVOKED]: "revoked",
};

function capabilityCode(capability: Capability): string | null {
	const name = Capability[capability];
	if (!name || capability === Capability.UNSPECIFIED) return null;
	const separator = name.lastIndexOf("_");
	return `${name.slice(0, separator)}.${name.slice(separator + 1)}`.toLowerCase();
}

export function delegatedSessionSummaryOf(
	session: Session | undefined,
): DelegatedSessionSummary | null {
	if (!session) return null;
	const { target, actor, issueTime, expireTime } = session;
	const status = STATUS[session.status];
	if (
		!session.id ||
		!target?.storeId ||
		!target.storeName ||
		!actor?.adminId ||
		!issueTime ||
		!expireTime ||
		!status
	) {
		return null;
	}
	return {
		sessionId: session.id,
		displayCode: session.displayCode,
		target: {
			storeId: target.storeId,
			sellerAccountId: target.sellerAccountId,
			storeName: target.storeName,
		},
		actor: { adminId: actor.adminId, displayName: actor.displayName },
		reason: { code: DelegationReason[session.reason] ?? "" },
		caseReference: session.caseReference || null,
		capabilities: session.capabilities
			.map(capabilityCode)
			.filter((code): code is string => code !== null),
		issuedAt: timestampDate(issueTime).toISOString(),
		expiresAt: timestampDate(expireTime).toISOString(),
		status,
		revision: session.revision,
	};
}

export function delegatedEndSummaryOf(
	summary: SessionSummary,
): DelegatedEndSummary {
	return {
		durationSeconds: summary.durationSeconds,
		operationCount: summary.operationCount,
		actionCounts: summary.actionCounts.map(({ action, succeededCount }) => ({
			action,
			succeededCount,
		})),
	};
}

async function callOwnSession<T>(
	call: (
		client: ReturnType<typeof createSessionClient>,
		sessionId: string,
	) => Promise<T>,
): Promise<T> {
	const sessionId = pageSessionId();
	if (!sessionId) throw new DelegatedSessionError("NO_SESSION_IN_URL");
	try {
		return await call(createSessionClient(), sessionId);
	} catch (raw) {
		const error = ConnectError.from(raw);
		throw new DelegatedSessionError(
			Code[error.code],
			error.code === Code.Unauthenticated,
		);
	}
}

function createSessionClient() {
	return createClient(DelegationAdminService, delegatedTransport());
}

export async function fetchDelegatedSessionCurrent(
	signal?: AbortSignal,
): Promise<DelegatedSessionSummary> {
	const response = await callOwnSession((client, sessionId) =>
		client.getSession({ sessionId }, { signal }),
	);
	const summary = delegatedSessionSummaryOf(response.session);
	if (!summary) throw new DelegatedSessionError("CONTRACT_MISMATCH");
	return summary;
}

export async function fetchDelegatedEndSummary(
	signal?: AbortSignal,
): Promise<DelegatedEndSummary> {
	const response = await callOwnSession((client, sessionId) =>
		client.getSessionSummary({ sessionId }, { signal }),
	);
	if (!response.summary) throw new DelegatedSessionError("CONTRACT_MISMATCH");
	return delegatedEndSummaryOf(response.summary);
}

export async function endDelegatedSession(): Promise<void> {
	const response = await callOwnSession((client, sessionId) =>
		client.endSession({ sessionId }),
	);
	const status = response.session?.status;
	if (
		status !== DelegationStatus.EXPIRED &&
		status !== DelegationStatus.REVOKED
	) {
		throw new DelegatedSessionError("END_UNPROVEN");
	}
}
