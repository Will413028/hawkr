/** @vitest-environment jsdom */

import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	ListSellerResponsesResponseSchema,
	QuoteAcceptability,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { twd } from "@/tests/helpers/money";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import AssistantWorkspace from "../AssistantWorkspace";
import { initialState } from "../useProcurementSession";

const mocked = vi.hoisted(() => ({
	session: null as unknown,
	list: vi.fn(),
}));

vi.mock("../useProcurementSession", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../useProcurementSession")>();
	return { ...actual, useProcurementSession: () => mocked.session };
});
vi.mock("../useRfqRuntimeSnapshot", () => {
	const runtime = {
		state: { status: "success" },
		publication: {
			publicationId: "p-1",
			version: "1",
			publishedAt: "2026-08-22T12:40:00Z",
			recipientCount: 2,
			queuedCount: 2,
			sellerFacingHash: "a".repeat(64),
		},
		counts: { responseCount: 1, shortlistCount: 0, error: null },
		refresh: vi.fn(),
	};
	return { useRfqRuntimeSnapshot: () => runtime };
});
vi.mock("@/lib/connect/procurement", async (importOriginal) => ({
	...(await importOriginal<typeof import("@/lib/connect/procurement")>()),
	buyerProcurementClient: () => ({ listSellerResponses: mocked.list }),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ children, href }: { children?: React.ReactNode; href: string }) =>
		React.createElement("a", { href }, children),
}));
vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	usePathname: () => "/account/messages/assistant/c-1",
}));
vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({
		status: "signedIn",
		activeRole: "buyer",
		identity: { accountId: "1001", nickname: "測試買家" },
	}),
}));

vi.stubGlobal(
	"ResizeObserver",
	class {
		observe() {}
		unobserve() {}
		disconnect() {}
	},
);

function session() {
	return {
		...initialState(),
		requestId: "r-1",
		revisionId: "v-1",
		conversationId: "c-1",
		stage: "ready",
		publishedPublication: {
			publicationId: "p-1",
			version: "1",
			publishedAt: "2026-08-22T12:40:00Z",
			recipientCount: 2,
			queuedCount: 2,
			sellerFacingHash: "a".repeat(64),
		},
		restoring: false,
		pendingSelectionCandidateIds: new Set<string>(),
	};
}

function responses() {
	return create(ListSellerResponsesResponseSchema, {
		sellerResponses: [
			{
				sellerResponseId: "s-1",
				sellerResponseVersion: "3",
				store: { id: "1", name: "帆布工坊" },
				submitTime: timestampFromDate(new Date("2026-12-01T00:00:00Z")),
				acceptability: QuoteAcceptability.ACCEPTABLE,
				quote: {
					offeredQuantity: 50,
					goodsAmount: twd(9000),
					shippingAmount: twd(200),
					taxAmount: twd(460),
					totalAmount: twd(9660),
					validUntilTime: timestampFromDate(new Date("2099-01-01T00:00:00Z")),
				},
			},
		],
	});
}

function viewport(desktop: boolean) {
	window.matchMedia = ((query: string) => ({
		matches: desktop,
		media: query,
		addEventListener: () => {},
		removeEventListener: () => {},
	})) as unknown as typeof window.matchMedia;
}

function mount() {
	render(
		React.createElement(AssistantWorkspace, { initialConversationId: "c-1" }),
		{ wrapper: IntlTestWrapper },
	);
}

const acceptLink = () => screen.findByRole("link", { name: "接受並結帳" });

beforeEach(() => {
	window.history.replaceState(null, "", "/account/messages/assistant/c-1");
	mocked.session = session();
	mocked.list.mockReset().mockResolvedValue(responses());
});

afterEach(cleanup);

describe("報價比較畫面", () => {
	it("帶 view=quotes 的對話網址在手機上直接打開比較畫面", async () => {
		viewport(false);
		window.history.replaceState(null, "", "?view=quotes");
		mount();

		const link = await acceptLink();
		expect(link.getAttribute("href")).toContain("conversation_id=c-1");
		expect(
			screen.getByRole("complementary", { name: "採購成果" }),
		).toBeTruthy();
		expect(mocked.list).toHaveBeenCalledWith(
			expect.objectContaining({ requestId: "r-1", publicationId: "p-1" }),
		);
	});

	it("從詢價狀態進出比較畫面，網址跟著記住或忘掉", async () => {
		viewport(true);
		mount();

		fireEvent.click(
			await screen.findByRole("button", { name: "比較供應商回價" }),
		);
		await acceptLink();
		expect(window.location.search).toBe("?view=quotes");

		fireEvent.click(screen.getByRole("button", { name: "返回詢價狀態" }));
		await waitFor(() =>
			expect(screen.queryByRole("link", { name: "接受並結帳" })).toBeNull(),
		);
		expect(window.location.search).toBe("");
	});

	it("讀取失敗可以重試", async () => {
		viewport(true);
		window.history.replaceState(null, "", "?view=quotes");
		mocked.list
			.mockReset()
			.mockRejectedValueOnce(new ConnectError("x", Code.Unavailable))
			.mockResolvedValue(responses());
		mount();

		fireEvent.click(await screen.findByRole("button", { name: "重試" }));
		await acceptLink();
	});

	it("沒有回價時顯示空清單說明", async () => {
		viewport(true);
		window.history.replaceState(null, "", "?view=quotes");
		mocked.list
			.mockReset()
			.mockResolvedValue(create(ListSellerResponsesResponseSchema, {}));
		mount();

		await screen.findByText(/目前還沒有收到正式回價/);
	});
});
