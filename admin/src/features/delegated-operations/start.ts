import { create } from "@bufbuild/protobuf";
import { type Timestamp, timestampMs } from "@bufbuild/protobuf/wkt";
import {
	type CreateDelegationHandoffRequest,
	CreateDelegationHandoffRequestSchema,
	type CreateDelegationHandoffResponse,
	type Session,
	type StartDelegationRequest,
	type StartDelegationResponse,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { DelegationStatus } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";

export type StartFailureCode = "INVALID_DELEGATED_OPERATION_CONTRACT";

export class DelegationStartError extends Error {
	constructor(readonly code: StartFailureCode) {
		super(code);
		this.name = "DelegationStartError";
	}
}

export interface StartFlowClient {
	startDelegation(
		request: StartDelegationRequest,
	): Promise<StartDelegationResponse>;
	createDelegationHandoff(
		request: CreateDelegationHandoffRequest,
	): Promise<CreateDelegationHandoffResponse>;
}

export interface StartFlowDeps {
	now?: () => number;
}

function isHandoffUrl(value: string): boolean {
	try {
		const url = new URL(value);
		return (
			(url.protocol === "https:" || url.protocol === "http:") &&
			(url.searchParams.get("code") ?? "") !== ""
		);
	} catch {
		return false;
	}
}

function ms(value: Timestamp | undefined): number {
	return value ? timestampMs(value) : Number.NaN;
}

function isRenderable(session: Session, now: number): boolean {
	return (
		session.status === DelegationStatus.ACTIVE && ms(session.expireTime) > now
	);
}

function echoesRequest(
	session: Session,
	request: StartDelegationRequest,
	now: number,
): boolean {
	const requested = new Set(request.capabilities);
	if (
		session.target?.storeId !== request.storeId ||
		session.reason !== request.reason ||
		session.caseReference !== request.caseReference ||
		!session.capabilities.every((capability) => requested.has(capability))
	) {
		return false;
	}
	if (request.ttlSeconds === undefined) return true;
	const limit = request.ttlSeconds * 1000;
	return (
		ms(session.expireTime) - ms(session.issueTime) <= limit &&
		ms(session.expireTime) - now <= limit
	);
}

export async function startSession(
	client: StartFlowClient,
	request: StartDelegationRequest,
	deps: StartFlowDeps = {},
): Promise<Session> {
	const now = deps.now ?? Date.now;
	const started = await client.startDelegation(request);
	const session = started.session;
	if (
		!session ||
		!isRenderable(session, now()) ||
		!echoesRequest(session, request, now())
	) {
		throw new DelegationStartError("INVALID_DELEGATED_OPERATION_CONTRACT");
	}
	return session;
}

export async function fetchHandoffUrl(
	client: StartFlowClient,
	sessionId: string,
): Promise<string> {
	const handoff = await client.createDelegationHandoff(
		create(CreateDelegationHandoffRequestSchema, { sessionId }),
	);
	if (!isHandoffUrl(handoff.handoffUrl)) {
		throw new DelegationStartError("INVALID_DELEGATED_OPERATION_CONTRACT");
	}
	return handoff.handoffUrl;
}
