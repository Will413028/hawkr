// @vitest-environment jsdom

import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	AppealUnavailableReason,
	GetMyStoreResponseSchema,
	type Measure,
	MeasureBasis,
	MeasureFindingSchema,
	MeasureKind,
	MeasureSchema,
	MeasureState,
	RemediationUnavailableReason,
	RiskGround,
	SellerCapability,
	StoreClosingKind,
	type StoreClosingSchema,
	StoreStatus,
	TerminationGround,
	ViolationSeverity,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	cleanup,
	fireEvent,
	render as renderWithoutIntl,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { activeStatuses } from "@/lib/seller/capability-fixtures";
import {
	APPEAL_SENTENCE,
	REMEDIATION_SENTENCE,
	unavailable,
} from "@/tests/support/server-unavailability";

const store = vi.hoisted(() => ({
	current: null as unknown,
	measures: [] as unknown[],
	measuresLoading: false,
	measuresError: null as string | null,
	measuresState: undefined as unknown,
}));
vi.mock("@/lib/hooks/useSellerMeasures", () => ({
	useSellerMeasures: (state: unknown) => {
		store.measuresState = state;
		return {
			records: store.measures,
			loading: store.measuresLoading,
			error: store.measuresError,
			refresh: async () => {},
		};
	},
}));
const mocks = vi.hoisted(() => ({
	cancel: vi.fn(),
	invalidate: vi.fn(async () => {}),
	toast: vi.fn(),
}));
const router = vi.hoisted(() => ({ replace: vi.fn() }));
vi.mock("@/lib/seller/repo", () => ({ cancelMyStoreClosing: mocks.cancel }));
vi.mock("@/lib/feedback/toast", () => ({ toast: { success: mocks.toast } }));
vi.mock("@/lib/navigation/use-observed-router", () => ({
	useObservedRouter: () => router,
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useInvalidateSellerSelf: () => mocks.invalidate,
	useSellerSelf: () => ({
		data: store.current,
		loading: false,
		error: null,
		refresh: async () => {},
	}),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({
		href,
		children,
		className,
	}: {
		href: string;
		children: React.ReactNode;
		className?: string;
	}) => React.createElement("a", { href, className }, children),
}));
vi.mock("@/components/ui/Button", () => ({
	default: ({
		href,
		disabled,
		children,
		...rest
	}: {
		href?: string;
		disabled?: boolean;
		children: React.ReactNode;
	}) =>
		href === undefined
			? React.createElement(
					"button",
					{ type: "button", disabled, ...rest },
					children,
				)
			: React.createElement("a", { href }, children),
}));

import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";
import SellerSuspendedNotice from "./SellerSuspendedNotice";

const render = (
	ui: React.ReactElement,
	options?: Parameters<typeof renderWithoutIntl>[1],
) => renderWithoutIntl(ui, { ...options, wrapper: IntlTestWrapper });

const C = SellerCapability;
const SUSPENDED = [
	C.ACCOUNT_SELF_READ,
	C.ACCOUNT_CLOSE,
	C.ORDER_FULFILL,
	C.NOTIFICATION,
];
const CLOSING = [C.ACCOUNT_SELF_READ, C.ORDER_FULFILL, C.NOTIFICATION];

function render_(
	init: Parameters<typeof create<typeof GetMyStoreResponseSchema>>[1],
) {
	store.current = create(GetMyStoreResponseSchema, init);
	return render(React.createElement(SellerSuspendedNotice));
}

afterEach(() => {
	cleanup();
	store.current = null;
	store.measures = [];
	store.measuresLoading = false;
	store.measuresError = null;
	store.measuresState = undefined;
	vi.clearAllMocks();
});

function violationMeasure(id: string, canAppeal: boolean): Measure {
	return create(MeasureSchema, {
		id,
		kind: MeasureKind.SUSPENSION,
		basis: MeasureBasis.VIOLATION,
		findings: [
			create(MeasureFindingSchema, {
				id: `f-${id}`,
				category: PolicyCategory.FOOD_SAFETY,
				severity: ViolationSeverity.HIGH,
			}),
		],
		statement: `理由 ${id}`,
		state: MeasureState.ACTIVE,
		canAppeal,
	});
}

function riskMeasure(
	id: string,
	canAppeal: boolean,
	extra: MessageInitShape<typeof MeasureSchema> = {},
): Measure {
	return create(MeasureSchema, {
		id,
		kind: MeasureKind.SUSPENSION,
		basis: MeasureBasis.RISK,
		riskGround: RiskGround.FRAUD,
		statement: `理由 ${id}`,
		state: MeasureState.ACTIVE,
		canAppeal,
		...extra,
	});
}

describe("SellerSuspendedNotice", () => {
	const OWNER_NOTICE =
		"已停止接單。還有 2 筆訂單或售後未結束，全部結束後商店會自動關閉。";
	const TERMINATION_NOTICE =
		"合作已終止，已停止接單。訂單與售後全部結束後商店會關閉。終止生效後 6 個月內申覆成立，可恢復同一家店。";
	const DELETION_NOTICE =
		"帳號刪除處理中，已停止接單。訂單與售後全部結束後會繼續刪除。";
	const PAYOUT_NOTICE = "還有款項尚未撥出，請確認收款帳戶可以收款。";

	const closing = (
		reasons: StoreClosingKind[],
		extra: MessageInitShape<typeof StoreClosingSchema> = {},
	) => ({
		store: { status: StoreStatus.CLOSING },
		closing: { reasons, unsettledOrderCount: 2, ...extra },
		capabilities: activeStatuses(CLOSING),
	});

	it.each([
		["賣家自己", [StoreClosingKind.ACCOUNT_OWNER], OWNER_NOTICE],
		["終止合作", [StoreClosingKind.TERMINATION], TERMINATION_NOTICE],
		["刪除帳號", [StoreClosingKind.ACCOUNT_DELETION], DELETION_NOTICE],
		[
			"自己加終止",
			[StoreClosingKind.ACCOUNT_OWNER, StoreClosingKind.TERMINATION],
			TERMINATION_NOTICE,
		],
		[
			"終止加刪除帳號",
			[StoreClosingKind.TERMINATION, StoreClosingKind.ACCOUNT_DELETION],
			DELETION_NOTICE,
		],
	])("%s 的關閉中畫面只顯示一種原因", (_name, reasons, expected) => {
		render_(closing(reasons));
		expect(screen.getByRole("heading", { name: "商店關閉中" })).toBeTruthy();
		expect(screen.getByText(expected)).toBeTruthy();
		for (const other of [OWNER_NOTICE, TERMINATION_NOTICE, DELETION_NOTICE]) {
			if (other !== expected) expect(screen.queryByText(other)).toBeNull();
		}
		expect(screen.queryByRole("button", { name: "取消關閉" })).toBeNull();
	});

	it("取消按鈕只在伺服器說可以取消時出現，取消成功後回到營業畫面", async () => {
		mocks.cancel.mockResolvedValue(undefined);
		const { rerender } = render_(
			closing([StoreClosingKind.ACCOUNT_OWNER], { canCancel: true }),
		);
		fireEvent.click(screen.getByRole("button", { name: "取消關閉" }));
		await waitFor(() => expect(mocks.invalidate).toHaveBeenCalledOnce());
		expect(mocks.cancel).toHaveBeenCalledOnce();
		expect(mocks.toast).toHaveBeenCalledWith("已取消關閉，商店恢復營業。");

		store.current = create(GetMyStoreResponseSchema, {
			store: { status: StoreStatus.ACTIVE },
		});
		rerender(React.createElement(SellerSuspendedNotice));
		expect(router.replace).toHaveBeenCalledWith("/seller-center/dashboard");
	});

	it("取消失敗時留在關閉中畫面", async () => {
		mocks.cancel.mockRejectedValue(new Error("down"));
		render_(closing([StoreClosingKind.ACCOUNT_OWNER], { canCancel: true }));
		fireEvent.click(screen.getByRole("button", { name: "取消關閉" }));
		await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
		expect(mocks.invalidate).not.toHaveBeenCalled();
		expect(mocks.toast).not.toHaveBeenCalled();
	});

	it.each([
		["關閉中", StoreStatus.CLOSING],
		["關閉後", StoreStatus.CLOSED],
	])("%s 有款項未撥出時顯示提示與查看收入", (_name, status) => {
		render_({
			store: { status },
			closing: {
				reasons: [StoreClosingKind.ACCOUNT_OWNER],
				hasUnsettledPayouts: true,
			},
		});
		expect(screen.getByText(PAYOUT_NOTICE)).toBeTruthy();
		expect(
			screen.getByRole("link", { name: "查看收入" }).getAttribute("href"),
		).toBe("/seller-center/wallet");
	});

	it("關閉後只剩款項提示", () => {
		render_({
			store: { status: StoreStatus.CLOSED },
			closing: {
				reasons: [StoreClosingKind.ACCOUNT_OWNER],
				hasUnsettledPayouts: true,
			},
		});
		expect(screen.getByRole("heading", { name: "商店已關閉" })).toBeTruthy();
		expect(screen.queryByText("目前仍可使用")).toBeNull();
	});

	it("沒有未撥款項時不顯示提示", () => {
		render_(closing([StoreClosingKind.ACCOUNT_OWNER]));
		expect(screen.queryByText(PAYOUT_NOTICE)).toBeNull();
	});

	it("關閉中的畫面不用停權字樣，也沒有商店設定連結", () => {
		const { container } = render_(closing([StoreClosingKind.ACCOUNT_OWNER]));
		expect(container.textContent).not.toContain("停權");
		expect(screen.queryByText("商店設定")).toBeNull();
		expect(store.measuresState).toBeUndefined();
	});

	it("營業中又沒停權的店家回到營業畫面", () => {
		render_({ store: { status: StoreStatus.ACTIVE } });
		expect(router.replace).toHaveBeenCalledWith("/seller-center/dashboard");
	});

	it("a suspended store can reach store settings to close the store", () => {
		render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		expect(
			screen.getByText("商店設定").closest("a")?.getAttribute("href"),
		).toBe("/seller-center/me");
	});

	it("only lists the links whose capability the store still has", () => {
		render_({
			...closing([StoreClosingKind.ACCOUNT_OWNER]),
			capabilities: activeStatuses([C.ACCOUNT_SELF_READ, C.ORDER_FULFILL]),
		});
		expect(screen.getByText("訂單管理")).toBeTruthy();
		expect(screen.queryByText("通知")).toBeNull();
	});

	it("reads only the ACTIVE measures", () => {
		render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		expect(store.measuresState).toBe(MeasureState.ACTIVE);
	});

	it("shows one card per active measure linking to it, appeal only where canAppeal", () => {
		store.measures = [violationMeasure("m1", true), riskMeasure("m2", false)];
		const { container } = render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		expect(screen.getByText("理由 m1")).toBeTruthy();
		expect(screen.getByText("理由 m2")).toBeTruthy();
		expect(screen.getByText("食品安全")).toBeTruthy();
		expect(screen.getByText("風險：詐欺")).toBeTruthy();
		const hrefs = screen
			.getAllByText("查看措施")
			.map((el) => el.closest("a")?.getAttribute("href"));
		expect(hrefs).toEqual(["/seller/measures/m1", "/seller/measures/m2"]);
		const links = screen.getAllByRole("link", { name: "提出申覆" });
		expect(links).toHaveLength(1);
		expect(links[0]?.getAttribute("href")).toBe("/seller/measures/m1/appeal");
		expect(screen.getAllByRole("button", { name: "提出申覆" })).toHaveLength(1);
		expect(container.textContent).not.toContain("停權僅能由平台管理員解除");
		expect(container.textContent).not.toContain("查看違規紀錄");
		expect(container.textContent).not.toContain("聯絡客服");
		expect(container.textContent).not.toContain("對停權決定有疑義");
	});

	it("an admin-created risk measure can be appealed when the server says so", () => {
		store.measures = [riskMeasure("r1", true)];
		render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		expect(
			screen.getByText("提出申覆").closest("a")?.getAttribute("href"),
		).toBe("/seller/measures/r1/appeal");
	});

	it("RISK 措施的解除請求入口：能用是連到該措施的連結，不能用是反灰按鈕並以 aria-describedby 關聯原因，VIOLATION 沒有", () => {
		store.measures = [
			riskMeasure("ok", false, { canRequestRemediation: true }),
			riskMeasure("wait", false, {
				remediationUnavailabilities: [
					unavailable(
						RemediationUnavailableReason.REMEDIATION_PENDING,
						REMEDIATION_SENTENCE.REMEDIATION_PENDING,
					),
				],
			}),
			violationMeasure("v", false),
		];
		render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		const link = screen.getByText("已改善，請求解除", { selector: "a" });
		expect(link.getAttribute("href")).toBe("/seller/measures/ok/remediation");
		const disabled = screen.getByRole("button", { name: "已改善，請求解除" });
		expect((disabled as HTMLButtonElement).disabled).toBe(true);
		const reason = document.getElementById(
			disabled.getAttribute("aria-describedby") ?? "",
		);
		expect(reason?.textContent).toBe(REMEDIATION_SENTENCE.REMEDIATION_PENDING);
		expect(screen.getAllByText("已改善，請求解除")).toHaveLength(2);
	});

	it("no card links to the appeal page when no measure is appealable: the entry is a disabled button with the server's first reason", () => {
		store.measures = [
			riskMeasure("r1", false, {
				appealUnavailabilities: [
					unavailable(
						AppealUnavailableReason.ALREADY_APPEALED,
						APPEAL_SENTENCE.ALREADY_APPEALED,
					),
					unavailable(AppealUnavailableReason.REVOKED, APPEAL_SENTENCE.REVOKED),
				],
			}),
		];
		render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		expect(screen.queryByRole("link", { name: "提出申覆" })).toBeNull();
		const button = screen.getByRole("button", { name: "提出申覆" });
		expect((button as HTMLButtonElement).disabled).toBe(true);
		expect(
			document.getElementById(button.getAttribute("aria-describedby") ?? "")
				?.textContent,
		).toBe(APPEAL_SENTENCE.ALREADY_APPEALED);
		expect(screen.getByText("查看措施")).toBeTruthy();
	});

	describe("終止合作生效後", () => {
		const termination = (
			extra: {
				canAppeal?: boolean;
				appealUnavailabilities?: ReturnType<typeof unavailable>[];
			} = {},
		) =>
			create(MeasureSchema, {
				id: "t1",
				kind: MeasureKind.TERMINATION,
				basis: MeasureBasis.CONTRACT,
				terminationGround: TerminationGround.LICENSE_REVOKED,
				state: MeasureState.ACTIVE,
				canAppeal: true,
				period: {
					startTime: timestampFromDate(new Date("2026-10-01T02:00:00Z")),
				},
				appealDeadlineTime: timestampFromDate(new Date("2027-04-04T02:00:00Z")),
				...extra,
			});
		const open = () =>
			render_({
				...closing([StoreClosingKind.TERMINATION]),
				suspended: true,
				capabilities: activeStatuses(SUSPENDED),
			});
		const openSuspended = () =>
			render_({
				store: { status: StoreStatus.ACTIVE },
				suspended: true,
				capabilities: activeStatuses(SUSPENDED),
			});

		it("關閉中的終止顯示終止專屬文字，不再說停權", () => {
			store.measures = [termination()];
			const { container } = open();
			expect(screen.getByRole("heading", { name: "商店關閉中" })).toBeTruthy();
			expect(screen.getByText(TERMINATION_NOTICE)).toBeTruthy();
			expect(container.textContent).not.toContain("停權");
		});

		it("卡片顯示終止生效時間、事由、申覆期限，申覆入口可用", () => {
			store.measures = [termination()];
			open();
			expect(screen.getByText("終止生效：2026/10/01 10:00")).toBeTruthy();
			expect(
				screen.getByText("措施：終止合作 · 事由：必要許可遭撤銷"),
			).toBeTruthy();
			expect(screen.getByText("申覆期限：2027/04/04 10:00")).toBeTruthy();
			expect(
				screen.getByRole("link", { name: "提出申覆" }).getAttribute("href"),
			).toBe("/seller/measures/t1/appeal");
		});

		it("申覆期限已過：反灰並附原因與期限", () => {
			store.measures = [
				termination({
					canAppeal: false,
					appealUnavailabilities: [
						unavailable(
							AppealUnavailableReason.APPEAL_WINDOW_ENDED,
							APPEAL_SENTENCE.APPEAL_WINDOW_ENDED,
						),
					],
				}),
			];
			open();
			expect(
				screen.getByText(
					`${APPEAL_SENTENCE.APPEAL_WINDOW_ENDED} · 申覆期限：2027/04/04 10:00`,
				),
			).toBeTruthy();
			expect(
				(screen.getByRole("button", { name: "提出申覆" }) as HTMLButtonElement)
					.disabled,
			).toBe(true);
		});

		it("終止公告有「終止原因」區段與「對終止決定有疑義？」入口，連到措施與申覆", () => {
			store.measures = [termination()];
			open();
			expect(screen.getByRole("heading", { name: "終止原因" })).toBeTruthy();
			expect(screen.queryByText("生效中的措施")).toBeNull();
			expect(
				screen.getByRole("heading", { name: "對終止決定有疑義？" }),
			).toBeTruthy();
			const entries = screen
				.getAllByRole("link", { name: "措施與申覆" })
				.map((a) => a.getAttribute("href"));
			expect(entries).toEqual(["/seller/measures"]);
		});

		it("停權公告沒有終止專屬的標題與疑義入口", () => {
			store.measures = [violationMeasure("m1", true)];
			openSuspended();
			expect(screen.queryByText("終止原因")).toBeNull();
			expect(screen.queryByText("對終止決定有疑義？")).toBeNull();
			expect(screen.getByText("生效中的措施")).toBeTruthy();
			expect(
				screen.getByRole("heading", { name: "商店已暫停營業" }),
			).toBeTruthy();
		});
	});

	it("shows the read failure instead of an empty list", () => {
		store.measuresError = "無法載入";
		render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		expect(screen.getByText("無法載入")).toBeTruthy();
	});

	it("no suspension notice promises a review or reply, or says only admins can lift it", () => {
		const variants: Measure[][] = [
			[],
			[violationMeasure("m1", true), riskMeasure("m2", false)],
			[riskMeasure("r1", true)],
		];
		for (const measures of variants) {
			store.measures = measures;
			const { container, unmount } = render_({
				store: { status: StoreStatus.ACTIVE },
				suspended: true,
				capabilities: activeStatuses(SUSPENDED),
			});
			expect(container.textContent).not.toContain("停權僅能由平台管理員解除");
			expect(container.textContent).not.toContain("複核");
			expect(container.textContent).not.toContain("回覆審核結果");
			unmount();
		}
		store.measuresError = "無法載入";
		const { container } = render_({
			store: { status: StoreStatus.ACTIVE },
			suspended: true,
			capabilities: activeStatuses(SUSPENDED),
		});
		expect(container.textContent).not.toContain("停權僅能由平台管理員解除");
		expect(container.textContent).not.toContain("複核");
		expect(container.textContent).not.toContain("回覆審核結果");
	});

	it("停權中又在關閉中的店看得到措施與關閉原因", () => {
		store.measures = [violationMeasure("m1", true)];
		render_({
			...closing([StoreClosingKind.ACCOUNT_OWNER], { canCancel: true }),
			suspended: true,
		});
		expect(screen.getByText(OWNER_NOTICE)).toBeTruthy();
		expect(screen.getByText("理由 m1")).toBeTruthy();
	});
});
