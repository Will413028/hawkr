import { timestampMs } from "@bufbuild/protobuf/wkt";
import { createClient } from "@connectrpc/connect";
import {
	DelegationAppService,
	type SellerDelegationAction,
	type SellerDelegationSession,
	SellerDelegationState,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_app_pb";
import {
	type AuditAction,
	type AuditResourceType,
	AuditResult,
	type Capability,
	type DelegationReason,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { authedTransport } from "@/lib/connect/transport";

type DelegationClient = ReturnType<typeof delegationAppClient>;

export function delegationAppClient() {
	return createClient(DelegationAppService, authedTransport());
}

export const DELEGATION_SESSIONS_PAGE_SIZE = 20;
export const DELEGATION_ACTIONS_PAGE_SIZE = 50;

export interface DelegationSessionView {
	id: string;
	displayCode: string;
	adminDisplayName: string;
	reason: DelegationReason;
	caseReference: string;
	capabilities: Capability[];
	startedAt: number;
	endedAt?: number;
	state: SellerDelegationState;
	readCount: number;
	changeCount: number;
	revealCount: number;
	recordsExpired: boolean;
}

export interface DelegationActionView {
	id: string;
	action: AuditAction;
	capability: Capability;
	resourceType: AuditResourceType;
	resourceId: string;
	resourceName: string;
	result: AuditResult;
	at: number;
}

export interface DelegationSessionsPage {
	sessions: DelegationSessionView[];
	nextPageToken: string;
	auditRetentionDays: number;
}

export interface DelegationActionsPage {
	actions: DelegationActionView[];
	nextPageToken: string;
}

export interface PageParams {
	pageSize?: number;
	pageToken?: string;
}

export function delegationSessionFrom(
	s: SellerDelegationSession,
): DelegationSessionView {
	return {
		id: s.id,
		displayCode: s.displayCode,
		adminDisplayName: s.adminDisplayName,
		reason: s.reason,
		caseReference: s.caseReference,
		capabilities: s.capabilities,
		startedAt: s.startTime ? timestampMs(s.startTime) : 0,
		endedAt: s.endTime ? timestampMs(s.endTime) : undefined,
		state: s.state,
		readCount: s.readCount,
		changeCount: s.changeCount,
		revealCount: s.revealCount,
		recordsExpired: s.recordsExpired,
	};
}

export function delegationActionFrom(
	a: SellerDelegationAction,
): DelegationActionView {
	return {
		id: a.id,
		action: a.action,
		capability: a.capability,
		resourceType: a.resourceType,
		resourceId: a.resourceId,
		resourceName: a.resourceName,
		result: a.result,
		at: a.createTime ? timestampMs(a.createTime) : 0,
	};
}

export function isSessionActive(session: DelegationSessionView): boolean {
	return session.state === SellerDelegationState.ACTIVE;
}

export function isFailedAction(action: DelegationActionView): boolean {
	return action.result === AuditResult.FAILED;
}

export async function listDelegationSessions(
	params: PageParams = {},
	client: () => DelegationClient = delegationAppClient,
): Promise<DelegationSessionsPage> {
	const res = await client().listMyDelegationSessions({
		pageSize: params.pageSize ?? DELEGATION_SESSIONS_PAGE_SIZE,
		pageToken: params.pageToken ?? "",
	});
	return {
		sessions: res.sessions.map(delegationSessionFrom),
		nextPageToken: res.nextPageToken,
		auditRetentionDays: res.auditRetentionDays,
	};
}

export async function listDelegationActions(
	sessionId: string,
	params: PageParams = {},
	client: () => DelegationClient = delegationAppClient,
): Promise<DelegationActionsPage> {
	const res = await client().listMyDelegationActions({
		sessionId,
		pageSize: params.pageSize ?? DELEGATION_ACTIONS_PAGE_SIZE,
		pageToken: params.pageToken ?? "",
	});
	return {
		actions: res.actions.map(delegationActionFrom),
		nextPageToken: res.nextPageToken,
	};
}
