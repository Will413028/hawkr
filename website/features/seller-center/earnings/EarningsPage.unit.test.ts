// @vitest-environment jsdom

import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	EarningsEntryKind,
	EarningsEntrySource,
	EarningsHoldReason,
	PaymentAccountStatus,
	PayoutTransferKind,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	EarningsEntrySchema,
	OnboardingAction,
	OnboardingReturnDestination,
	OnboardingTaskId,
	OnboardingTaskState,
	PaymentAccountSchema,
	PayoutStoreSchema,
	PayoutTransferSchema,
	SellerCapability,
	StoreStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	focusManager,
	QueryClient,
	QueryClientProvider,
} from "@tanstack/react-query";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
	within,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { onboardingFixture } from "@/lib/seller/onboarding-fixtures";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import EarningsPage from "./EarningsPage";

const rpc = vi.hoisted(() => ({
	getMyPayoutStores: vi.fn(),
	getMyEarningsBalances: vi.fn(),
	getMyEarningsSummary: vi.fn(),
	listMyEarningsEntries: vi.fn(),
	listMyPayoutTransfers: vi.fn(),
	createPayoutViewSession: vi.fn(),
	createPaymentOnboardingSession: vi.fn(),
	refreshMyPaymentAccount: vi.fn(),
}));
const state = vi.hoisted(() => ({
	search: "",
	self: null as unknown,
	rerender: () => {},
	fetchClientSecret: null as null | (() => Promise<string>),
	failEmbedded: null as null | (() => void),
}));
const router = vi.hoisted(() => ({ replace: vi.fn() }));

vi.mock("@/lib/connect/seller", () => ({ sellerAppClient: () => rpc }));
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "7", activeRole: "seller" }),
}));
vi.mock("@/lib/seller-data/scope", () => ({
	useSellerDataScope: () => ({ hasCapability: () => true }),
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({ data: state.self }),
	useMyStoreId: () => undefined,
	useMyPaymentAccount: () => ({
		account: null,
		loading: false,
		error: null,
		refetch: vi.fn(),
	}),
	useRefreshPaymentAccount: () => async () => {},
}));
vi.mock("next/navigation", async (importOriginal) => ({
	...(await importOriginal<typeof import("next/navigation")>()),
	useSearchParams: () => new URLSearchParams(state.search),
}));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => router,
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ href, children }: { href: string; children: React.ReactNode }) =>
		React.createElement("a", { href }, children),
}));
vi.mock("next/dynamic", () => ({
	default: () =>
		function EmbeddedStub(props: {
			fetchClientSecret: () => Promise<string>;
			onLoadError: () => void;
		}) {
			state.fetchClientSecret = props.fetchClientSecret;
			state.failEmbedded = props.onLoadError;
			return React.createElement("div", { "data-testid": "embedded" });
		},
}));

function money(units: number, currencyCode = "TWD") {
	return { currencyCode, units: BigInt(units), nanos: 0 };
}

function payoutStore(
	storeId: string,
	storeName: string,
	status = StoreStatus.ACTIVE,
	task: [OnboardingTaskState, OnboardingAction] = [
		OnboardingTaskState.COMPLETED,
		OnboardingAction.NONE,
	],
) {
	return create(PayoutStoreSchema, {
		storeId,
		storeName,
		storeCode: `code-${storeId}`,
		createTime: timestampFromDate(new Date("2025-10-31T16:30:00Z")),
		status,
		paymentAccount: create(PaymentAccountSchema, {
			status: PaymentAccountStatus.ENABLED,
			payoutsActive: true,
		}),
		paymentTask: onboardingFixture([
			{
				id: OnboardingTaskId.PAYMENT_ACCOUNT,
				state: task[0],
				action: task[1],
				status: "伺服器的收款句",
			},
		]).tasks[0],
	});
}

function entry(init: MessageInitShape<typeof EarningsEntrySchema>) {
	return create(EarningsEntrySchema, {
		kind: EarningsEntryKind.ORIGINAL,
		recordTime: timestampFromDate(new Date("2026-12-24T16:30:00Z")),
		...init,
	});
}

function currentStore(capabilities: SellerCapability[]) {
	return {
		store: { id: "1", status: StoreStatus.ACTIVE, onboardingCompleted: true },
		capabilities: capabilities.map((capability) => ({
			capability,
			active: true,
			missing: [],
		})),
	};
}

function deferred<T>() {
	let resolve!: (value: T) => void;
	const promise = new Promise<T>((done) => {
		resolve = done;
	});
	return { promise, resolve };
}

function show() {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	const tree = () =>
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				QueryClientProvider,
				{ client },
				React.createElement(EarningsPage),
			),
		);
	const view = render(tree());
	state.rerender = () => view.rerender(tree());
	return view;
}

async function desktopList(name: string) {
	const [list] = await screen.findAllByRole("list", { name });
	return within(list as HTMLElement);
}

async function openTransfers() {
	await act(async () => {
		fireEvent.click(await screen.findByRole("tab", { name: "轉入紀錄" }));
	});
}

beforeEach(() => {
	state.search = "";
	state.self = currentStore([SellerCapability.ORDER_FULFILL]);
	router.replace.mockReset();
	router.replace.mockImplementation((href: string) => {
		if (!href.includes("?")) return;
		state.search = href.split("?")[1] ?? "";
		state.rerender();
	});
	for (const fn of Object.values(rpc)) fn.mockReset();
	rpc.getMyPayoutStores.mockResolvedValue({
		stores: [payoutStore("1", "甲店")],
	});
	rpc.getMyEarningsBalances.mockResolvedValue({
		balances: [],
		unknownOrderCount: 0,
	});
	rpc.getMyEarningsSummary.mockResolvedValue({ summaries: [] });
	rpc.listMyEarningsEntries.mockResolvedValue({
		entries: [],
		nextPageToken: "",
	});
	rpc.listMyPayoutTransfers.mockResolvedValue({
		transfers: [],
		nextPageToken: "",
	});
	rpc.createPayoutViewSession.mockRejectedValue(
		new ConnectError("no account", Code.FailedPrecondition),
	);
});

afterEach(() => {
	focusManager.setFocused(undefined);
	cleanup();
});

describe("四個餘額", () => {
	it("處理中與待轉入一定顯示；保留中與待收回大於 0 才顯示，待轉入附原因與金額", async () => {
		rpc.getMyEarningsBalances.mockResolvedValue({
			unknownOrderCount: 2,
			balances: [
				{
					processingAmount: money(100),
					pendingAmount: money(30),
					pendingAmounts: [
						{
							holdReason: EarningsHoldReason.PAYOUT_ACCOUNT_INACTIVE,
							amount: money(30),
						},
					],
					heldAmount: money(0),
					owedBackAmount: money(0),
				},
				{
					processingAmount: money(5, "USD"),
					pendingAmount: money(0, "USD"),
					pendingAmounts: [],
					heldAmount: money(7, "USD"),
					owedBackAmount: money(9, "USD"),
				},
			],
		});
		show();

		const twd = within(await screen.findByTestId("earnings-balance-TWD"));
		expect(twd.getByText("NT$ 100")).toBeTruthy();
		expect(twd.getByText("收款帳戶尚未開通，開通後會自動轉入。")).toBeTruthy();
		expect(twd.queryByText("保留中")).toBeNull();
		expect(twd.queryByText("待收回")).toBeNull();

		const usd = within(screen.getByTestId("earnings-balance-USD"));
		expect(usd.getByText("保留中")).toBeTruthy();
		expect(usd.getByText("US$ 7.00", { exact: false })).toBeTruthy();
		expect(usd.getByText("待收回")).toBeTruthy();
		expect(
			screen.getByText("有 2 筆訂單的金額還在確認，尚未計入。"),
		).toBeTruthy();
	});
});

describe("明細", () => {
	it("每種明細的文案、金額加減與「（調整）」，日期用台北時區", async () => {
		rpc.listMyEarningsEntries.mockResolvedValue({
			nextPageToken: "",
			entries: [
				entry({
					id: "a",
					source: EarningsEntrySource.CAPTURE,
					orderNo: "A1",
					orderAmount: money(100),
					feeAmount: money(3),
					netAmount: money(97),
				}),
				entry({
					id: "b",
					source: EarningsEntrySource.REFUND,
					orderNo: "A2",
					netAmount: money(-10),
				}),
				entry({
					id: "c",
					source: EarningsEntrySource.DISPUTE,
					orderNo: "A3",
					netAmount: money(-20),
				}),
				entry({
					id: "d",
					source: EarningsEntrySource.DISPUTE,
					kind: EarningsEntryKind.REVERSAL,
					orderNo: "A4",
					netAmount: money(20),
				}),
				entry({
					id: "e",
					source: EarningsEntrySource.PLATFORM,
					orderNo: "A5",
					netAmount: money(4),
				}),
				entry({
					id: "f",
					source: EarningsEntrySource.REFUND,
					kind: EarningsEntryKind.ADJUSTMENT,
					orderNo: "A6",
					netAmount: money(-1),
				}),
			],
		});
		show();

		const list = await desktopList("收入明細");
		for (const label of [
			"訂單收款",
			"退款給買家",
			"銀行爭議扣款",
			"銀行爭議返還",
			"平台負擔",
			"退款給買家（調整）",
		]) {
			expect(list.getAllByText(label).length).toBeGreaterThan(0);
		}
		expect(list.getByText("買家付款 NT$ 100，金流手續費 NT$ 3")).toBeTruthy();
		expect(list.getByText("超過這張訂單淨收入的部分由平台負擔。")).toBeTruthy();
		expect(list.getByText("+NT$ 97")).toBeTruthy();
		expect(list.getByText("−NT$ 10")).toBeTruthy();
		expect(list.queryByText("銀行爭議返還（調整）")).toBeNull();
		expect(list.getAllByText("2026/12/25", { exact: false })).toHaveLength(6);
	});

	it("轉入紀錄的三種種類", async () => {
		rpc.listMyPayoutTransfers.mockResolvedValue({
			nextPageToken: "",
			transfers: [
				PayoutTransferKind.TRANSFER,
				PayoutTransferKind.REVERSAL,
				PayoutTransferKind.EXTERNAL,
			].map((kind) =>
				create(PayoutTransferSchema, {
					id: `t${kind}`,
					kind,
					orderNo: `B${kind}`,
					amount: money(10),
				}),
			),
		});
		show();
		await openTransfers();

		const list = await desktopList("轉入紀錄");
		expect(list.getByText("轉入收款帳戶")).toBeTruthy();
		expect(list.getByText("從收款帳戶收回")).toBeTruthy();
		expect(list.getByText("平台以其他方式撥付")).toBeTruthy();
	});

	it.each([
		["營業中且能處理訂單", [SellerCapability.ORDER_FULFILL], true],
		["進不去訂單頁", [], false],
	])("%s 的店：訂單編號是否連到訂單", async (_name, capabilities, linked) => {
		state.self = currentStore(capabilities);
		rpc.listMyEarningsEntries.mockResolvedValue({
			nextPageToken: "",
			entries: [
				entry({
					id: "a",
					source: EarningsEntrySource.REFUND,
					orderNo: "A1",
					netAmount: money(-1),
				}),
			],
		});
		show();

		const list = await desktopList("收入明細");
		const link = list.queryByRole("link", { name: "訂單編號 A1" });
		expect(link?.getAttribute("href") ?? null).toBe(
			linked ? "/seller-center/orders/A1" : null,
		);
		expect(list.getByText("訂單編號 A1", { exact: false })).toBeTruthy();
	});

	it("載入更多帶上一頁的游標", async () => {
		rpc.listMyEarningsEntries.mockImplementation(
			({ pageToken }: { pageToken: string }) =>
				Promise.resolve({
					nextPageToken: pageToken ? "" : "next",
					entries: [
						entry({
							id: pageToken || "first",
							source: EarningsEntrySource.REFUND,
							orderNo: pageToken ? "P2" : "P1",
							netAmount: money(-1),
						}),
					],
				}),
		);
		show();

		await act(async () => {
			fireEvent.click(await screen.findByRole("button", { name: "載入更多" }));
		});
		const list = await desktopList("收入明細");
		await waitFor(() =>
			expect(list.getByText("訂單編號 P2", { exact: false })).toBeTruthy(),
		);
		expect(list.getByText("訂單編號 P1", { exact: false })).toBeTruthy();
		expect(screen.queryByRole("button", { name: "載入更多" })).toBeNull();
	});

	it("讀取失敗顯示失敗句與重試", async () => {
		rpc.listMyEarningsEntries.mockRejectedValueOnce(
			new ConnectError("down", Code.Unavailable),
		);
		show();

		await act(async () => {
			fireEvent.click(await screen.findByRole("button", { name: "重試" }));
		});
		await waitFor(() =>
			expect(screen.queryByText("無法讀取收入，請稍後再試。")).toBeNull(),
		);
		expect(rpc.listMyEarningsEntries).toHaveBeenCalledTimes(2);
	});
});

describe("換店與換月", () => {
	const twoStores = () => ({
		stores: [
			payoutStore("1", "甲店"),
			payoutStore("2", "乙店", StoreStatus.CLOSED),
		],
	});
	const balancesOf = (units: number) => ({
		unknownOrderCount: 0,
		balances: [
			{
				processingAmount: money(units),
				pendingAmount: money(0),
				pendingAmounts: [],
			},
		],
	});

	it("兩間以上才有切換，已關閉的標「已關閉」，選擇寫進網址", async () => {
		rpc.getMyPayoutStores.mockResolvedValue(twoStores());
		show();

		const select = await screen.findByRole("combobox", { name: "店家" });
		expect(
			within(select).getByRole("option", { name: "乙店（已關閉）" }),
		).toBeTruthy();
		fireEvent.change(select, { target: { value: "2" } });
		expect(router.replace).toHaveBeenCalledWith(
			"/seller-center/earnings?store=2",
			{ scroll: false },
		);
		await waitFor(() =>
			expect(rpc.getMyEarningsBalances).toHaveBeenCalledWith({ storeId: "2" }),
		);
	});

	it("只有一間店不顯示切換", async () => {
		show();
		await screen.findByRole("tab", { name: "收入明細" });
		expect(screen.queryByRole("combobox", { name: "店家" })).toBeNull();
	});

	it("網址的店不是自己的：退回預設店", async () => {
		state.search = "store=999";
		rpc.getMyPayoutStores.mockResolvedValue(twoStores());
		show();
		await waitFor(() =>
			expect(rpc.getMyEarningsBalances).toHaveBeenCalledWith({ storeId: "1" }),
		);
		expect(rpc.getMyEarningsBalances).not.toHaveBeenCalledWith({
			storeId: "999",
		});
	});

	it("前一間店的慢回應晚到，不蓋掉新選的店", async () => {
		rpc.getMyPayoutStores.mockResolvedValue(twoStores());
		const slow = deferred<ReturnType<typeof balancesOf>>();
		rpc.getMyEarningsBalances.mockImplementation(
			({ storeId }: { storeId: string }) =>
				storeId === "1" ? slow.promise : Promise.resolve(balancesOf(222)),
		);
		show();

		fireEvent.change(await screen.findByRole("combobox", { name: "店家" }), {
			target: { value: "2" },
		});
		await screen.findByText("NT$ 222");
		await act(async () => slow.resolve(balancesOf(111)));
		expect(screen.getByText("NT$ 222")).toBeTruthy();
		expect(screen.queryByText("NT$ 111")).toBeNull();
	});

	it("前一個月的慢回應晚到，不蓋掉新選的月份", async () => {
		const slow = deferred<unknown>();
		const summary = (units: number) => ({
			summaries: [
				{ orderPaymentAmount: money(units), netAmount: money(units) },
			],
		});
		rpc.getMyEarningsSummary.mockImplementation(
			({ month }: { month: number }) =>
				month === 1 ? Promise.resolve(summary(222)) : slow.promise,
		);
		vi.useFakeTimers({ toFake: ["Date"] });
		vi.setSystemTime(new Date("2026-02-10T00:00:00Z"));
		try {
			show();
			fireEvent.change(await screen.findByLabelText("月份"), {
				target: { value: "2026-01" },
			});
			expect((await screen.findAllByText("NT$ 222")).length).toBeGreaterThan(0);
			await act(async () => slow.resolve(summary(111)));
			expect(screen.queryAllByText("NT$ 111")).toHaveLength(0);
		} finally {
			vi.useRealTimers();
		}
	});

	it("摘要預設台北時區的本月", async () => {
		vi.useFakeTimers({ toFake: ["Date"] });
		vi.setSystemTime(new Date("2026-12-31T16:30:00Z"));
		try {
			show();
			await waitFor(() =>
				expect(rpc.getMyEarningsSummary).toHaveBeenCalledWith({
					storeId: "1",
					year: 2027,
					month: 1,
				}),
			);
		} finally {
			vi.useRealTimers();
		}
	});
});

describe("店家狀態", () => {
	it.each([
		["未認證", StoreStatus.ACTIVE, OnboardingTaskState.LOCKED],
		["營業中", StoreStatus.ACTIVE, OnboardingTaskState.COMPLETED],
		["關閉中", StoreStatus.CLOSING, OnboardingTaskState.COMPLETED],
		["已關閉", StoreStatus.CLOSED, OnboardingTaskState.ACTION_REQUIRED],
	])(
		"%s：同一頁，有餘額、收款帳戶、摘要與明細分頁",
		async (_n, status, task) => {
			rpc.getMyPayoutStores.mockResolvedValue({
				stores: [
					payoutStore("1", "甲店", status, [task, OnboardingAction.NONE]),
				],
			});
			show();
			expect(await screen.findByRole("tab", { name: "收入明細" })).toBeTruthy();
			expect(screen.getByRole("region", { name: "收款帳戶" })).toBeTruthy();
			expect(screen.getByRole("region", { name: "餘額" })).toBeTruthy();
			expect(screen.getByLabelText("月份")).toBeTruthy();
		},
	);

	it("沒有任何店：導到開店入口", async () => {
		rpc.getMyPayoutStores.mockResolvedValue({ stores: [] });
		show();
		await waitFor(() =>
			expect(router.replace).toHaveBeenCalledWith("/seller/onboarding"),
		);
	});

	it("「前往設定」替選到的店開通，目的地是收入頁", async () => {
		state.search = "store=2";
		rpc.getMyPayoutStores.mockResolvedValue({
			stores: [
				payoutStore("1", "甲店"),
				payoutStore("2", "乙店", StoreStatus.CLOSED, [
					OnboardingTaskState.ACTION_REQUIRED,
					OnboardingAction.START_PAYMENT_ONBOARDING,
				]),
			],
		});
		rpc.createPaymentOnboardingSession.mockRejectedValue(
			new ConnectError("x", Code.Internal),
		);
		show();

		await act(async () => {
			fireEvent.click(await screen.findByRole("button", { name: "前往設定" }));
		});
		expect(rpc.createPaymentOnboardingSession).toHaveBeenCalledWith(
			expect.objectContaining({
				storeId: "2",
				destination: OnboardingReturnDestination.WEBSITE_EARNINGS,
			}),
		);
	});

	it("未認證的目前店家可從收款帳戶前往商家認證", async () => {
		state.self = {
			store: { id: "1", status: StoreStatus.ACTIVE, onboardingCompleted: true },
			capabilities: [],
		};
		rpc.getMyPayoutStores.mockResolvedValue({
			stores: [
				payoutStore("1", "甲店", StoreStatus.ACTIVE, [
					OnboardingTaskState.LOCKED,
					OnboardingAction.NONE,
				]),
			],
		});
		show();
		const link = await screen.findByRole("link", { name: "查看" });
		expect(link.getAttribute("href")).toBe("/seller-center/me/certifications");
	});
});

describe("撥款元件", () => {
	it.each([Code.FailedPrecondition, Code.NotFound])(
		"拿不到 session（%s）：不顯示元件也不顯示錯誤，保留轉入紀錄",
		async (code) => {
			rpc.createPayoutViewSession.mockRejectedValue(
				new ConnectError("no", code),
			);
			show();
			await openTransfers();
			await waitFor(() =>
				expect(rpc.createPayoutViewSession).toHaveBeenCalled(),
			);
			await act(async () => {});
			expect(screen.queryByText("撥款到銀行")).toBeNull();
			expect(screen.queryByTestId("embedded")).toBeNull();
			expect(screen.queryByRole("alert")).toBeNull();
			expect(screen.getByRole("tab", { name: "轉入紀錄" })).toBeTruthy();
		},
	);

	it("讀取失敗顯示失敗句與重試，重試成功後顯示元件", async () => {
		rpc.createPayoutViewSession.mockRejectedValueOnce(
			new ConnectError("down", Code.Unavailable),
		);
		rpc.createPayoutViewSession.mockResolvedValue({
			provider: {
				case: "stripe",
				value: { clientSecret: "cs", publishableKey: "pk" },
			},
		});
		show();
		await openTransfers();
		await act(async () => {
			fireEvent.click(await screen.findByRole("button", { name: "重試" }));
		});
		expect(await screen.findByTestId("embedded")).toBeTruthy();
		expect(screen.getByText("撥款到銀行")).toBeTruthy();
	});
});

describe("撥款檢視 session", () => {
	function session(clientSecret: string) {
		return {
			provider: {
				case: "stripe",
				value: { clientSecret, publishableKey: "pk_test_dummy" },
			},
		};
	}

	async function refocus() {
		await act(async () => {
			focusManager.setFocused(false);
			focusManager.setFocused(true);
		});
	}

	it("無法使用的答案不永久快取：回到分頁時重問", async () => {
		show();
		await openTransfers();
		await waitFor(() =>
			expect(rpc.createPayoutViewSession).toHaveBeenCalledTimes(1),
		);
		expect(screen.queryByTestId("embedded")).toBeNull();

		rpc.createPayoutViewSession.mockResolvedValue(session("first"));
		await refocus();
		expect(await screen.findByTestId("embedded")).toBeTruthy();
	});

	it("內嵌中的 session 回到分頁時不重建；第一次 client secret 用這個 session，之後每次是新的", async () => {
		rpc.createPayoutViewSession.mockResolvedValue(session("first"));
		show();
		await openTransfers();
		await screen.findByTestId("embedded");
		await refocus();
		expect(rpc.createPayoutViewSession).toHaveBeenCalledTimes(1);

		await expect(state.fetchClientSecret?.()).resolves.toBe("first");
		expect(rpc.createPayoutViewSession).toHaveBeenCalledTimes(1);
		rpc.createPayoutViewSession.mockResolvedValue(session("second"));
		await expect(state.fetchClientSecret?.()).resolves.toBe("second");
		expect(rpc.createPayoutViewSession).toHaveBeenCalledTimes(2);
	});

	it("元件載入失敗後重試：用新的 session，不重用已經給出去的 client secret", async () => {
		rpc.createPayoutViewSession.mockResolvedValue(session("first"));
		show();
		await openTransfers();
		await screen.findByTestId("embedded");
		await expect(state.fetchClientSecret?.()).resolves.toBe("first");

		await act(async () => state.failEmbedded?.());
		rpc.createPayoutViewSession.mockResolvedValue(session("second"));
		await act(async () => {
			fireEvent.click(await screen.findByRole("button", { name: "重試" }));
		});
		await screen.findByTestId("embedded");
		await expect(state.fetchClientSecret?.()).resolves.toBe("second");
	});
});

describe("月份選單", () => {
	beforeEach(() => {
		vi.useFakeTimers({ toFake: ["Date"] });
		vi.setSystemTime(new Date("2026-02-10T00:00:00Z"));
	});
	afterEach(() => {
		vi.useRealTimers();
	});

	async function monthSelect() {
		return (await screen.findByRole("combobox", {
			name: "月份",
		})) as HTMLSelectElement;
	}

	const options = (select: HTMLSelectElement) =>
		[...select.options].map((option) => [option.value, option.textContent]);

	it("從開店的台北時區月份到本月，新到舊", async () => {
		show();
		const select = await monthSelect();
		expect(options(select)).toEqual([
			["2026-02", "2026年2月"],
			["2026-01", "2026年1月"],
			["2025-12", "2025年12月"],
			["2025-11", "2025年11月"],
		]);
		expect(select.value).toBe("2026-02");
	});

	it("切到開店較晚的店：早於開店的已選月份改成開店月", async () => {
		const late = payoutStore("2", "乙店");
		late.createTime = timestampFromDate(new Date("2026-01-15T00:00:00Z"));
		rpc.getMyPayoutStores.mockResolvedValue({
			stores: [payoutStore("1", "甲店"), late],
		});
		show();
		fireEvent.change(await monthSelect(), { target: { value: "2025-11" } });
		fireEvent.change(screen.getByRole("combobox", { name: "店家" }), {
			target: { value: "2" },
		});
		await waitFor(() =>
			expect(rpc.getMyEarningsSummary).toHaveBeenCalledWith({
				storeId: "2",
				year: 2026,
				month: 1,
			}),
		);
		const select = await monthSelect();
		expect(select.value).toBe("2026-01");
		expect(select.options).toHaveLength(2);
		expect(rpc.getMyEarningsSummary).not.toHaveBeenCalledWith({
			storeId: "2",
			year: 2025,
			month: 11,
		});
	});
});

describe("店名已清除的關閉店家", () => {
	it("切換選單改用店家代碼", async () => {
		rpc.getMyPayoutStores.mockResolvedValue({
			stores: [
				payoutStore("1", "甲店"),
				payoutStore("2", "", StoreStatus.CLOSED),
			],
		});
		show();
		const select = await screen.findByRole("combobox", { name: "店家" });
		expect(
			within(select).getByRole("option", { name: "商店 code-2（已關閉）" }),
		).toBeTruthy();
	});
});

describe("站外撥付的日期", () => {
	it("清單日期用登記時間，另列匯款日；轉入收款帳戶沒有匯款日", async () => {
		rpc.listMyPayoutTransfers.mockResolvedValue({
			nextPageToken: "",
			transfers: [
				create(PayoutTransferSchema, {
					id: "x",
					kind: PayoutTransferKind.EXTERNAL,
					orderNo: "B1",
					amount: money(10),
					transferTime: timestampFromDate(new Date("2026-12-24T16:30:00Z")),
					sentDate: { year: 2026, month: 11, day: 3 },
				}),
				create(PayoutTransferSchema, {
					id: "y",
					kind: PayoutTransferKind.TRANSFER,
					orderNo: "B2",
					amount: money(10),
				}),
			],
		});
		show();
		await openTransfers();

		const list = await desktopList("轉入紀錄");
		const [external, transfer] = list.getAllByRole("listitem");
		expect(external.textContent).toContain("匯款日 2026/11/03");
		expect(external.textContent).toContain("2026/12/25");
		expect(transfer.textContent).not.toContain("匯款日");
	});
});
