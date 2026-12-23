// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { createRouterTransport } from "@connectrpc/connect";
import {
	DelegationAppService,
	ListMyDelegationActionsResponseSchema,
	ListMyDelegationSessionsResponseSchema,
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
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render as renderWithoutIntl,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const rpc = vi.hoisted(() => ({
	sessions: vi.fn(),
	actions: vi.fn(),
}));
vi.mock("@/lib/connect/transport", () => ({
	authedTransport: () =>
		createRouterTransport(({ service }) => {
			service(DelegationAppService, {
				listMyDelegationSessions: (req) => rpc.sessions(req),
				listMyDelegationActions: (req) => rpc.actions(req),
			});
		}),
}));
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7", activeRole: "seller" }),
}));
vi.mock("@/components/shared/AppIcon", () => ({ default: () => null }));

import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import DelegationActivityPage from "./DelegationActivityPage";

const START = Date.UTC(2026, 11, 12, 2, 2);

function session(id: string, over: Record<string, unknown> = {}) {
	return create(SellerDelegationSessionSchema, {
		id,
		displayCode: `OPS-${id}`,
		adminDisplayName: "王小明",
		reason: DelegationReason.CONTENT_GOVERNANCE,
		caseReference: "HK-2026-0001",
		capabilities: [Capability.PRODUCTS_READ],
		startTime: timestampFromMs(START),
		endTime: timestampFromMs(START + 17 * 60_000),
		state: SellerDelegationState.ENDED,
		readCount: 0,
		changeCount: 5,
		revealCount: 1,
		...over,
	});
}

function action(id: string, over: Record<string, unknown> = {}) {
	return create(SellerDelegationActionSchema, {
		id,
		action: AuditAction.PRODUCT_UPDATE,
		capability: Capability.PRODUCTS_WRITE,
		resourceType: AuditResourceType.PRODUCT,
		resourceId: "P-88",
		resourceName: "",
		result: AuditResult.SUCCEEDED,
		createTime: timestampFromMs(START + 60_000),
		...over,
	});
}

function render() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	return renderWithoutIntl(React.createElement(DelegationActivityPage), {
		wrapper: ({ children }: { children: React.ReactNode }) =>
			React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(IntlTestWrapper, null, children),
			),
	});
}

beforeEach(() => {
	rpc.sessions.mockReset();
	rpc.actions.mockReset();
});
afterEach(cleanup);

describe("DelegationActivityPage", () => {
	it("shows the empty state when nobody has operated the store", async () => {
		rpc.sessions.mockReturnValue(
			create(ListMyDelegationSessionsResponseSchema, { sessions: [] }),
		);
		render();
		expect(
			await screen.findByText("目前沒有任何平台人員代行過你的店家"),
		).toBeTruthy();
		expect(screen.getByText("之後若有，會在這裡逐筆列出")).toBeTruthy();
	});

	it("replaces the counts and the actions of a session past retention with one line", async () => {
		rpc.sessions.mockReturnValue(
			create(ListMyDelegationSessionsResponseSchema, {
				sessions: [
					session("A", {
						recordsExpired: true,
						changeCount: 0,
						revealCount: 0,
					}),
				],
				auditRetentionDays: 730,
			}),
		);
		render();
		expect(
			await screen.findByText("操作紀錄已超過 730 天的保留期限"),
		).toBeTruthy();
		expect(screen.queryByText(/讀取|修改/)).toBeNull();
		expect(screen.queryByRole("button", { name: "查看動作" })).toBeNull();
		expect(rpc.actions).not.toHaveBeenCalled();
	});

	it("lists each session with state, reason, case, period and counts", async () => {
		rpc.sessions.mockReturnValue(
			create(ListMyDelegationSessionsResponseSchema, {
				sessions: [
					session("A"),
					session("B", {
						state: SellerDelegationState.ACTIVE,
						endTime: undefined,
						reason: DelegationReason.SELLER_REQUEST,
					}),
					session("C", { state: SellerDelegationState.EXPIRED }),
					session("D", { state: SellerDelegationState.REVOKED }),
				],
			}),
		);
		render();
		expect(await screen.findByText("OPS-A")).toBeTruthy();
		for (const label of ["已結束", "進行中", "已到期", "已由平台撤銷"]) {
			expect(screen.getAllByText(label).length).toBe(1);
		}
		expect(
			screen.getAllByText("理由：內容治理 · 案件：HK-2026-0001").length,
		).toBe(3);
		expect(
			screen.getByText("理由：賣家要求 · 案件：HK-2026-0001"),
		).toBeTruthy();
		expect(screen.getAllByText("12/12 10:02 至 10:19").length).toBe(3);
		expect(screen.getByText("12/12 10:02 開始")).toBeTruthy();
		expect(screen.getAllByText("讀 0 / 改 5 / 看完整個資 1").length).toBe(4);
		expect(rpc.actions).not.toHaveBeenCalled();
	});

	it("loads actions only when a row is expanded, failed ones included", async () => {
		rpc.sessions.mockReturnValue(
			create(ListMyDelegationSessionsResponseSchema, {
				sessions: [session("A"), session("B")],
			}),
		);
		rpc.actions.mockReturnValue(
			create(ListMyDelegationActionsResponseSchema, {
				actions: [action("1"), action("2", { result: AuditResult.FAILED })],
				nextPageToken: "next",
			}),
		);
		render();
		await screen.findByText("OPS-A");
		expect(rpc.actions).not.toHaveBeenCalled();
		fireEvent.click(screen.getAllByRole("button", { name: "查看動作" })[0]);
		await waitFor(() => expect(rpc.actions).toHaveBeenCalledTimes(1));
		expect(rpc.actions.mock.calls[0][0].sessionId).toBe("A");
		expect(await screen.findByText("失敗")).toBeTruthy();
		expect(screen.getByRole("button", { name: "載入更多動作" })).toBeTruthy();
		expect(screen.queryByRole("button", { name: /刪除|關閉/ })).toBeNull();
	});

	it("shows the date on actions written on a later day than the session start", async () => {
		rpc.sessions.mockReturnValue(
			create(ListMyDelegationSessionsResponseSchema, {
				sessions: [session("A")],
			}),
		);
		rpc.actions.mockReturnValue(
			create(ListMyDelegationActionsResponseSchema, {
				actions: [
					action("1"),
					action("2", {
						createTime: timestampFromMs(START + 3 * 24 * 60 * 60_000 + 60_000),
					}),
				],
			}),
		);
		render();
		await screen.findByText("OPS-A");
		fireEvent.click(screen.getByRole("button", { name: "查看動作" }));
		expect(await screen.findByText("10:03")).toBeTruthy();
		expect(screen.getByText("12/15 10:03")).toBeTruthy();
	});

	it("offers more sessions only while a next page token exists", async () => {
		rpc.sessions.mockReturnValueOnce(
			create(ListMyDelegationSessionsResponseSchema, {
				sessions: [session("A")],
				nextPageToken: "t2",
			}),
		);
		rpc.sessions.mockReturnValueOnce(
			create(ListMyDelegationSessionsResponseSchema, {
				sessions: [session("B")],
			}),
		);
		render();
		await screen.findByText("OPS-A");
		fireEvent.click(screen.getByRole("button", { name: "載入更多代行紀錄" }));
		expect(await screen.findByText("OPS-B")).toBeTruthy();
		expect(rpc.sessions.mock.calls[1][0].pageToken).toBe("t2");
		expect(
			screen.queryByRole("button", { name: "載入更多代行紀錄" }),
		).toBeNull();
	});
});
