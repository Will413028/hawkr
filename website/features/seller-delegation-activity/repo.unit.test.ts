import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import {
	createClient,
	createRouterTransport,
	type ServiceImpl,
} from "@connectrpc/connect";
import {
	DelegationAppService,
	type ListMyDelegationActionsRequest,
	type ListMyDelegationSessionsRequest,
	SellerDelegationActionSchema,
	SellerDelegationSessionSchema,
	SellerDelegationState,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_app_pb";
import {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	DelegationReason,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { describe, expect, it } from "vitest";
import {
	DELEGATION_ACTIONS_PAGE_SIZE,
	DELEGATION_SESSIONS_PAGE_SIZE,
	isFailedAction,
	isSessionActive,
	listDelegationActions,
	listDelegationSessions,
} from "./repo";

function session(id: string, over: Record<string, unknown> = {}) {
	return create(SellerDelegationSessionSchema, {
		id,
		displayCode: "OPS-0123456789ABC",
		adminDisplayName: "王小明",
		reason: DelegationReason.CONTENT_GOVERNANCE,
		caseReference: "HK-2026-0001",
		capabilities: [Capability.PRODUCTS_READ],
		startTime: timestampFromMs(1_800_000_000_000),
		endTime: timestampFromMs(1_800_000_600_000),
		state: SellerDelegationState.ENDED,
		readCount: 1,
		changeCount: 2,
		revealCount: 3,
		...over,
	});
}

function action(id: string, over: Record<string, unknown> = {}) {
	return create(SellerDelegationActionSchema, {
		id,
		action: AuditAction.ORDER_PII_REVEAL,
		capability: Capability.ORDERS_READ,
		resourceType: AuditResourceType.ORDER,
		resourceId: "O1",
		resourceName: "",
		result: AuditResult.SUCCEEDED,
		createTime: timestampFromMs(1_800_000_300_000),
		...over,
	});
}

function harness(
	handlers: Partial<ServiceImpl<typeof DelegationAppService>> = {},
) {
	const seen = {
		sessions: [] as ListMyDelegationSessionsRequest[],
		actions: [] as ListMyDelegationActionsRequest[],
	};
	const transport = createRouterTransport((r) =>
		r.service(DelegationAppService, {
			listMyDelegationSessions(req) {
				seen.sessions.push(req);
				return {
					sessions: [session("0196a2b0-0000-7000-8000-000000000001")],
					nextPageToken: "next-s",
				};
			},
			listMyDelegationActions(req) {
				seen.actions.push(req);
				return { actions: [action("a1")], nextPageToken: "next-a" };
			},
			...handlers,
		}),
	);
	return { client: () => createClient(DelegationAppService, transport), seen };
}

describe("listDelegationSessions", () => {
	it("maps the session to the view and carries the next page token", async () => {
		const { client, seen } = harness();
		const page = await listDelegationSessions({}, client);
		expect(seen.sessions[0]).toMatchObject({
			pageSize: DELEGATION_SESSIONS_PAGE_SIZE,
			pageToken: "",
		});
		expect(page.nextPageToken).toBe("next-s");
		expect(page.sessions).toEqual([
			{
				id: "0196a2b0-0000-7000-8000-000000000001",
				displayCode: "OPS-0123456789ABC",
				adminDisplayName: "王小明",
				reason: DelegationReason.CONTENT_GOVERNANCE,
				caseReference: "HK-2026-0001",
				capabilities: [Capability.PRODUCTS_READ],
				startedAt: 1_800_000_000_000,
				endedAt: 1_800_000_600_000,
				state: SellerDelegationState.ENDED,
				readCount: 1,
				changeCount: 2,
				revealCount: 3,
				recordsExpired: false,
			},
		]);
	});

	it("sends the previous page token to get the next page", async () => {
		const { client, seen } = harness();
		await listDelegationSessions({ pageToken: "next-s", pageSize: 5 }, client);
		expect(seen.sessions[0]).toMatchObject({
			pageToken: "next-s",
			pageSize: 5,
		});
	});

	it("leaves endedAt empty for a session still in progress and reports it active", async () => {
		const { client } = harness({
			listMyDelegationSessions: () => ({
				sessions: [
					session("10", {
						endTime: undefined,
						state: SellerDelegationState.ACTIVE,
					}),
				],
				nextPageToken: "",
			}),
		});
		const page = await listDelegationSessions({}, client);
		expect(page.sessions[0]?.endedAt).toBeUndefined();
		expect(page.nextPageToken).toBe("");
		expect(page.sessions[0] && isSessionActive(page.sessions[0])).toBe(true);
	});

	it("never sends a store id, the server derives the store from the caller", async () => {
		const { client, seen } = harness();
		await listDelegationSessions({}, client);
		expect(Object.keys(seen.sessions[0] ?? {})).not.toContain("storeId");
	});
});

describe("listDelegationActions", () => {
	it("asks for one session and maps reads, reveals and failures", async () => {
		const { client } = harness({
			listMyDelegationActions: (req) => ({
				actions: [
					action("a1"),
					action("a2", {
						action: AuditAction.PRODUCT_READ,
						result: AuditResult.FAILED,
					}),
				],
				nextPageToken: req.pageToken ? "" : "next-a",
			}),
		});
		const page = await listDelegationActions(
			"0196a2b0-0000-7000-8000-000000000001",
			{},
			client,
		);
		expect(page.nextPageToken).toBe("next-a");
		expect(page.actions.map((a) => [a.id, a.action, a.at])).toEqual([
			["a1", AuditAction.ORDER_PII_REVEAL, 1_800_000_300_000],
			["a2", AuditAction.PRODUCT_READ, 1_800_000_300_000],
		]);
		expect(page.actions.map(isFailedAction)).toEqual([false, true]);
		const next = await listDelegationActions(
			"0196a2b0-0000-7000-8000-000000000001",
			{ pageToken: page.nextPageToken },
			client,
		);
		expect(next.nextPageToken).toBe("");
	});

	it("sends the session id, the default page size and the page token", async () => {
		const { client, seen } = harness();
		await listDelegationActions(
			"0196a2b0-0000-7000-8000-000000000001",
			{ pageToken: "t" },
			client,
		);
		expect(seen.actions[0]).toMatchObject({
			sessionId: "0196a2b0-0000-7000-8000-000000000001",
			pageSize: DELEGATION_ACTIONS_PAGE_SIZE,
			pageToken: "t",
		});
	});
});
