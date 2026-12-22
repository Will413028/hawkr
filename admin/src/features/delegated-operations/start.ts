import { type Timestamp, timestampMs } from "@bufbuild/protobuf/wkt";
import type {
	Session,
	StartDelegationRequest,
	StartDelegationResponse,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { DelegationStatus } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";

export type StartFailureCode =
	| "INVALID_DELEGATED_OPERATION_CONTRACT"
	| "WORKSPACE_ORIGIN_MISSING";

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
}

export interface StartFlowDeps {
	now?: () => number;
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
): Promise<{ session: Session; url: string }> {
	const now = deps.now ?? Date.now;
	const origin = workspaceOrigin();
	if (!origin) {
		throw new DelegationStartError("WORKSPACE_ORIGIN_MISSING");
	}
	const started = await client.startDelegation(request);
	const session = started.session;
	if (
		!session ||
		!isRenderable(session, now()) ||
		!echoesRequest(session, request, now())
	) {
		throw new DelegationStartError("INVALID_DELEGATED_OPERATION_CONTRACT");
	}
	return {
		session,
		url: `${origin}/adm/${encodeURIComponent(session.id)}/products`,
	};
}

const DEV_WORKSPACE_ORIGIN = "http://localhost:3000";

export function workspaceOrigin(): string | null {
	const configured = process.env.NEXT_PUBLIC_WORKSPACE_ORIGIN?.trim();
	const origin =
		configured ||
		(process.env.NODE_ENV === "production" ? "" : DEV_WORKSPACE_ORIGIN);
	try {
		const url = new URL(origin);
		return url.protocol === "https:" || url.protocol === "http:"
			? url.origin
			: null;
	} catch {
		return null;
	}
}
