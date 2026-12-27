// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	BadRequestSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import {
	GetMyReportResponseSchema,
	ListMyReportsResponseSchema,
	MyReportItemSchema,
	MyReportSubmissionSchema,
	ReportOutcome,
	ReportTargetKind,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	commonPolicyCategory,
	moderationMyReportItemOutcomeUnset,
	moderationReportOutcome,
	moderationReportTargetKind,
} from "@hawkr/ui-text/keys";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import { createTranslator, NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { uiTextFor } from "@/lib/i18n/ui-text";
import { messagesFor } from "@/lib/intl/config";

const mocks = vi.hoisted(() => ({
	listMyReports: vi.fn(),
	getMyReport: vi.fn(),
	addReportSupplement: vi.fn(),
}));
vi.mock("./api", () => mocks);
vi.mock("@/lib/auth/use-account-status", () => ({
	useAccountStatus: () => "signedIn",
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "1", activeRole: "buyer" }),
}));
vi.mock("@/components/shared/Link", async () => {
	const react = await import("react");
	return {
		default: ({
			href,
			children,
			...rest
		}: {
			href: string;
			children?: React.ReactNode;
		}) => react.createElement("a", { href, ...rest }, children),
	};
});
vi.mock(
	"@/features/after-sales/components/AfterSalePhotoUploader",
	async () => {
		const react = await import("react");
		return {
			uploadPublicPhoto: vi.fn(),
			default: (props: {
				value: { token: string; previewUrl: string }[];
				error?: string;
				onChange: (next: { token: string; previewUrl: string }[]) => void;
				onUploadingChange: (v: boolean) => void;
			}) => {
				const button = (label: string, onClick: () => void) =>
					react.createElement("button", { type: "button", onClick }, label);
				return react.createElement(
					"div",
					null,
					react.createElement(
						"p",
						{ "data-testid": "evidence-error" },
						props.error,
					),
					react.createElement("p", null, `附件數 ${props.value.length}`),
					button("加附件", () => {
						props.onUploadingChange(true);
						props.onChange([{ token: "t1", previewUrl: "u" }]);
						props.onUploadingChange(false);
					}),
					button("移除附件", () => props.onChange([])),
				);
			},
		};
	},
);

import MyReportsClient from "@/features/account/screens/reports/MyReportsClient";
import ReportDetailClient from "@/features/account/screens/reports/ReportDetailClient";

const ut = uiTextFor("zh-TW");
const when = timestampFromDate(new Date("2026-11-01T02:03:00Z"));

function wrap(node: React.ReactNode) {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	});
	return React.createElement(
		QueryClientProvider,
		{ client },
		React.createElement(NextIntlClientProvider, {
			locale: "zh-TW",
			messages: messagesFor("zh-TW"),
			children: node,
		}),
	);
}

function report(
	over: {
		id?: string;
		description?: string;
		target?: { kind: ReportTargetKind; id: string };
		outcome?: ReportOutcome;
		productName?: string;
		storeName?: string;
		decisionNote?: string;
	} = {},
) {
	return create(MyReportItemSchema, {
		id: "r1",
		target: { kind: ReportTargetKind.STORE, id: "s1" },
		category: PolicyCategory.FRAUD,
		description: "我的檢舉內容",
		createTime: when,
		storeName: "店-s1",
		...over,
	});
}

function detail(
	item: ReturnType<typeof report>,
	supplementCount = 0,
	evidence: { first?: number; supplement?: number } = {},
	flags: { canSupplement?: boolean; supplementMax?: number } = {},
) {
	return create(GetMyReportResponseSchema, {
		report: item,
		canSupplement: flags.canSupplement ?? true,
		supplementMax: flags.supplementMax ?? 10,
		submissions: [
			create(MyReportSubmissionSchema, {
				category: item.category,
				description: "我的檢舉內容",
				createTime: when,
				evidenceCount: evidence.first ?? 0,
			}),
			...Array.from({ length: supplementCount }, (_, i) =>
				create(MyReportSubmissionSchema, {
					category: item.category,
					description: `補充內容${i}`,
					createTime: { seconds: BigInt(1_800_000_000 + i) },
					evidenceCount: i === 0 ? (evidence.supplement ?? 0) : 0,
				}),
			),
		],
	});
}

const text = (m: Parameters<typeof ut>[0] | undefined) =>
	ut(m ?? { key: "common.unknown" });
const reason = (c: PolicyCategory) => `原因：${text(commonPolicyCategory(c))}`;

function serverError(code: Code, message: string) {
	return new ConnectError("server", code, undefined, [
		{ desc: LocalizedMessageSchema, value: { locale: "zh-TW", message } },
	]);
}

const renderDetail = () =>
	render(wrap(React.createElement(ReportDetailClient, { reportId: "r1" })));

afterEach(() => {
	cleanup();
	vi.clearAllMocks();
});

const item = (
	id: string,
	kind: ReportTargetKind,
	targetId: string,
	names: { productName?: string; storeName?: string } = {},
) =>
	report({
		id,
		description: "",
		target: { kind, id: targetId },
		storeName: undefined,
		...names,
	});
const storeItem = (id: string, storeId: string) =>
	item(id, ReportTargetKind.STORE, storeId, { storeName: `店-${storeId}` });

const list = (reports: ReturnType<typeof report>[], nextPageToken = "") =>
	create(ListMyReportsResponseSchema, { reports, nextPageToken });

describe("MyReportsClient", () => {
	it("renders every target kind and links each item to its detail", async () => {
		mocks.listMyReports.mockResolvedValue(
			list([
				item("c1", ReportTargetKind.POST, "post1"),
				item("p1", ReportTargetKind.PRODUCT, "prod1", {
					productName: "改名前的蘋果",
					storeName: "改名前的果園",
				}),
				report({ id: "r1", description: "店家檢舉說明" }),
			]),
		);
		render(wrap(React.createElement(MyReportsClient)));
		await screen.findByText(
			text(moderationReportTargetKind(ReportTargetKind.POST)),
		);
		expect(screen.getByText("改名前的蘋果")).toBeTruthy();
		expect(screen.getByText("改名前的果園")).toBeTruthy();
		expect(screen.getByText("店-s1")).toBeTruthy();
		expect(screen.getByText("店家檢舉說明")).toBeTruthy();
		expect(
			screen.getAllByText(ut(moderationMyReportItemOutcomeUnset())),
		).toHaveLength(3);
		expect(
			screen.getAllByRole("link").map((l) => l.getAttribute("href")),
		).toEqual([
			"/account/reports/c1",
			"/account/reports/p1",
			"/account/reports/r1",
		]);
	});

	it("shows no status text for an outcome added after this build", async () => {
		mocks.listMyReports.mockResolvedValue(
			list([report({ outcome: 99 as ReportOutcome })]),
		);
		render(wrap(React.createElement(MyReportsClient)));
		await screen.findByText("店-s1");
		expect(
			screen.queryByText(ut(moderationMyReportItemOutcomeUnset())),
		).toBeNull();
		expect(screen.getByText(reason(PolicyCategory.FRAUD))).toBeTruthy();
	});

	it("shows the empty state when there are no reports", async () => {
		mocks.listMyReports.mockResolvedValue(
			create(ListMyReportsResponseSchema, {}),
		);
		render(wrap(React.createElement(MyReportsClient)));
		await waitFor(() => expect(screen.getByText("尚無檢舉紀錄")).toBeTruthy());
	});
});

describe("MyReportsClient fixes", () => {
	it("keeps loaded items and shows the error inline when load more fails", async () => {
		mocks.listMyReports
			.mockResolvedValueOnce(
				create(ListMyReportsResponseSchema, {
					reports: [storeItem("r1", "s1")],
					nextPageToken: "t2",
				}),
			)
			.mockRejectedValueOnce(new ConnectError("boom", Code.Unavailable));
		render(wrap(React.createElement(MyReportsClient)));
		fireEvent.click(await screen.findByRole("button", { name: "載入更多" }));
		await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
		expect(screen.getByText("店-s1")).toBeTruthy();
		expect(screen.getByRole("button", { name: "載入更多" })).toBeTruthy();
	});

	it("shows the target kind where the response has no name", async () => {
		mocks.listMyReports.mockResolvedValue(
			list([
				item("p1", ReportTargetKind.PRODUCT, "prod1", { storeName: "果園" }),
				item("s1", ReportTargetKind.STORE, "s1"),
			]),
		);
		render(wrap(React.createElement(MyReportsClient)));
		await screen.findByText("果園");
		expect(
			screen.getByText(
				text(moderationReportTargetKind(ReportTargetKind.PRODUCT)),
			),
		).toBeTruthy();
		expect(
			screen.getByText(
				text(moderationReportTargetKind(ReportTargetKind.STORE)),
			),
		).toBeTruthy();
	});

	it.each([
		[ReportOutcome.INSUFFICIENT, "需要補充內容"],
		[ReportOutcome.DUPLICATE, "已結案（重複檢舉）"],
		[ReportOutcome.ABUSIVE, "已結案（濫用檢舉）"],
	])("labels outcome %s with the catalog text", async (outcome, label) => {
		mocks.listMyReports.mockResolvedValue(list([report({ outcome })]));
		render(wrap(React.createElement(MyReportsClient)));
		expect(await screen.findByText(label)).toBeTruthy();
	});

	it("keeps the load-more button when a loaded item has no target", async () => {
		mocks.listMyReports.mockResolvedValue(
			list([create(MyReportItemSchema, { id: "x1" })], "t2"),
		);
		render(wrap(React.createElement(MyReportsClient)));
		await screen.findByRole("button", { name: "載入更多" });
		expect(screen.queryByText("尚無檢舉紀錄")).toBeNull();
	});
});

describe("ReportDetailClient", () => {
	it("shows the under-review text when the outcome is unset, with the supplement button", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 2));
		renderDetail();
		await waitFor(() => expect(screen.getByText("店-s1")).toBeTruthy());
		expect(ut(moderationMyReportItemOutcomeUnset())).toBe("審核中");
		expect(screen.getByText("審核中")).toBeTruthy();
		expect(screen.getByRole("button", { name: "補充說明" })).toBeTruthy();
	});

	it("hides the supplement button once the report has an outcome", async () => {
		mocks.getMyReport.mockResolvedValue(
			detail(
				report({ outcome: ReportOutcome.VIOLATION }),
				1,
				{},
				{ canSupplement: false },
			),
		);
		renderDetail();
		await screen.findByText(
			text(moderationReportOutcome(ReportOutcome.VIOLATION)),
		);
		expect(screen.queryByRole("button", { name: "補充說明" })).toBeNull();
	});

	it("shows the decision note under the platform note heading", async () => {
		mocks.getMyReport.mockResolvedValue(
			detail(
				report({
					outcome: ReportOutcome.VIOLATION,
					decisionNote: "已下架商品",
				}),
				0,
				{},
				{ canSupplement: false },
			),
		);
		renderDetail();
		expect(
			(await screen.findByTestId("store-report-resolution-note")).textContent,
		).toBe("已下架商品");
		expect(screen.getByText("平台說明")).toBeTruthy();
	});

	it("has no platform note without a decision note", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 0));
		renderDetail();
		await screen.findByText("店-s1");
		expect(screen.queryByText("平台說明")).toBeNull();
		expect(screen.queryByTestId("store-report-resolution-note")).toBeNull();
	});

	it("keeps supplementing open while insufficient and drops the label once supplemented", async () => {
		mocks.getMyReport.mockResolvedValue(
			detail(report({ outcome: ReportOutcome.INSUFFICIENT }), 0),
		);
		mocks.addReportSupplement.mockResolvedValue(detail(report(), 1));
		mocks.listMyReports.mockResolvedValue(list([]));
		const invalidate = vi.spyOn(QueryClient.prototype, "invalidateQueries");
		renderDetail();
		await screen.findByText("需要補充內容");
		fireEvent.click(screen.getByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "補上的內容" },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await screen.findByText("已收到補充說明");
		expect(screen.queryByText("需要補充內容")).toBeNull();
		expect(screen.getByText("審核中")).toBeTruthy();
		expect(invalidate).toHaveBeenCalledWith({
			queryKey: ["buyer", "1", "buyer", "my-reports"],
			exact: true,
		});
		invalidate.mockRestore();
	});

	it("lists every submission with its own category, order number and time", async () => {
		const response = detail(
			report({
				target: { kind: ReportTargetKind.PRODUCT, id: "p1" },
				productName: "改名前的蘋果",
				storeName: "改名前的果園",
			}),
			2,
		);
		response.submissions[0].orderNo = "A001";
		response.submissions[1].category = PolicyCategory.COUNTERFEIT;
		response.submissions[2].orderNo = "B002";
		mocks.getMyReport.mockResolvedValue(response);
		renderDetail();
		await screen.findByText("補充內容0");
		expect(screen.getByText("改名前的蘋果")).toBeTruthy();
		expect(screen.getByText("改名前的果園")).toBeTruthy();
		expect(screen.getByText("我的檢舉內容")).toBeTruthy();
		expect(screen.getByText("補充內容1")).toBeTruthy();
		expect(screen.getByText("訂單編號：A001")).toBeTruthy();
		expect(screen.getByText("訂單編號：B002")).toBeTruthy();
		expect(screen.getByText(reason(PolicyCategory.COUNTERFEIT))).toBeTruthy();
		expect(screen.getAllByText(reason(PolicyCategory.FRAUD))).toHaveLength(2);
	});

	it("hides the supplement button when the server says can_supplement is false and shows the count", async () => {
		mocks.getMyReport.mockResolvedValue(
			detail(report(), 10, {}, { canSupplement: false }),
		);
		renderDetail();
		await waitFor(() =>
			expect(screen.getByText("補充說明（10/10）")).toBeTruthy(),
		);
		expect(screen.queryByRole("button", { name: "補充說明" })).toBeNull();
	});

	it("takes the heading's maximum from supplement_max, not a client constant", async () => {
		mocks.getMyReport.mockResolvedValue(
			detail(report(), 2, {}, { supplementMax: 7 }),
		);
		renderDetail();
		await waitFor(() =>
			expect(screen.getByText("補充說明（2/7）")).toBeTruthy(),
		);
	});

	it("shows the (n/10) count and the evidence counts without thumbnails", async () => {
		mocks.getMyReport.mockResolvedValue(
			detail(report(), 2, { first: 2, supplement: 1 }),
		);
		renderDetail();
		await waitFor(() =>
			expect(screen.getByText("補充說明（2/10）")).toBeTruthy(),
		);
		expect(screen.getByText("已附 2 張佐證")).toBeTruthy();
		expect(screen.getByText("已附 1 張佐證")).toBeTruthy();
		expect(screen.queryByRole("img")).toBeNull();
	});

	it("renders the not-found presentation for a missing report", async () => {
		mocks.getMyReport.mockRejectedValue(
			new ConnectError("missing", Code.NotFound),
		);
		renderDetail();
		await waitFor(() =>
			expect(screen.getByTestId("store-report-not-found")).toBeTruthy(),
		);
		expect(screen.queryByRole("button", { name: "補充說明" })).toBeNull();
	});

	it("submits a supplement, shows the received text and refreshes the detail", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 2));
		mocks.addReportSupplement.mockResolvedValue(detail(report(), 3));
		renderDetail();
		fireEvent.click(await screen.findByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "  新的補充  " },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await waitFor(() =>
			expect(screen.getByText("已收到補充說明")).toBeTruthy(),
		);
		expect(mocks.addReportSupplement).toHaveBeenCalledWith(
			expect.objectContaining({
				reportId: "r1",
				category: PolicyCategory.FRAUD,
				description: "新的補充",
				requestId: expect.stringMatching(/^[0-9a-f-]{36}$/),
				evidenceStagedTokens: [],
			}),
		);
		expect(screen.getByText("補充說明（3/10）")).toBeTruthy();
	});

	it("uses can_supplement and supplement_max of the AddReportSupplement response afterwards", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 2));
		mocks.addReportSupplement.mockResolvedValue(
			detail(
				report(),
				3,
				{},
				{
					canSupplement: false,
					supplementMax: 3,
				},
			),
		);
		renderDetail();
		fireEvent.click(await screen.findByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "最後一則" },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await waitFor(() =>
			expect(screen.getByText("補充說明（3/3）")).toBeTruthy(),
		);
		expect(screen.queryByRole("button", { name: "補充說明" })).toBeNull();
	});

	it("does not submit a blank supplement", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 0));
		renderDetail();
		fireEvent.click(await screen.findByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "   " },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await waitFor(() => expect(screen.getByText("請填寫說明")).toBeTruthy());
		expect(mocks.addReportSupplement).not.toHaveBeenCalled();
	});

	it("on failed_precondition shows the server error and re-reads the detail", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 0));
		mocks.addReportSupplement.mockRejectedValue(
			new ConnectError("resolved", Code.FailedPrecondition),
		);
		renderDetail();
		fireEvent.click(await screen.findByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "內容" },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
		await waitFor(() => expect(mocks.getMyReport).toHaveBeenCalledTimes(2));
	});
});

describe("SupplementDialog fixes", () => {
	async function openAndSubmit() {
		renderDetail();
		fireEvent.click(await screen.findByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "內容" },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
	}

	it("shows a server field violation on the description field", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 0));
		mocks.addReportSupplement.mockRejectedValue(
			new ConnectError("bad", Code.InvalidArgument, undefined, [
				{
					desc: BadRequestSchema,
					value: {
						fieldViolations: [
							{
								field: "description",
								description: "x",
								localizedMessage: {
									locale: "zh-TW",
									message: "說明含不允許的內容",
								},
							},
						],
					},
				},
			]),
		);
		await openAndSubmit();
		await waitFor(() =>
			expect(screen.getByText("說明含不允許的內容")).toBeTruthy(),
		);
		expect(screen.queryByRole("alert")).toBeNull();
	});

	it("closes the dialog on failed_precondition and shows the error on the page", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 0));
		mocks.addReportSupplement.mockRejectedValue(
			new ConnectError("已有處理結果", Code.FailedPrecondition),
		);
		await openAndSubmit();
		await waitFor(() => expect(mocks.getMyReport).toHaveBeenCalledTimes(2));
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
		expect(screen.getByRole("alert")).toBeTruthy();
		expect(screen.queryByRole("button", { name: "送出補充說明" })).toBeNull();
	});
});

const ALL_KINDS = Object.values(ReportTargetKind).filter(
	(k): k is ReportTargetKind =>
		typeof k === "number" && k !== ReportTargetKind.UNSPECIFIED,
);

describe("report of every target kind", () => {
	it.each(ALL_KINDS)("kind %s is linked from the list", async (kind) => {
		mocks.listMyReports.mockResolvedValue(list([item("k1", kind, "x1")]));
		render(wrap(React.createElement(MyReportsClient)));
		expect((await screen.findByRole("link")).getAttribute("href")).toBe(
			"/account/reports/k1",
		);
	});

	it.each(ALL_KINDS)("kind %s without a name shows the kind", async (kind) => {
		mocks.getMyReport.mockResolvedValue(
			detail(report({ target: { kind, id: "x1" }, storeName: undefined }), 0),
		);
		renderDetail();
		expect(
			await screen.findByText(text(moderationReportTargetKind(kind))),
		).toBeTruthy();
		expect(screen.getByRole("button", { name: "補充說明" })).toBeTruthy();
	});

	it("supplements a chat message report marked insufficient", async () => {
		const target = { kind: ReportTargetKind.CHAT_MESSAGE, id: "m1" };
		const chat = { target, storeName: undefined, description: "" };
		mocks.getMyReport.mockResolvedValue(
			detail(report({ ...chat, outcome: ReportOutcome.INSUFFICIENT }), 0),
		);
		mocks.addReportSupplement.mockResolvedValue(detail(report(chat), 1));
		renderDetail();
		await screen.findByText("需要補充內容");
		fireEvent.click(screen.getByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "補上的內容" },
		});
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await screen.findByText("已收到補充說明");
		expect(mocks.addReportSupplement).toHaveBeenCalledWith(
			expect.objectContaining({ category: PolicyCategory.FRAUD }),
		);
	});
});

describe("SupplementDialog rejected attachments", () => {
	const rejected = new ConnectError(
		"server",
		Code.FailedPrecondition,
		undefined,
		[
			{
				desc: BadRequestSchema,
				value: {
					fieldViolations: [
						{
							field: "evidence_staged_tokens",
							description: "x",
							localizedMessage: {
								locale: "zh-TW",
								message: "附件超過上限",
							},
						},
					],
				},
			},
		],
	);

	it("keeps the input, shows the sentence on the field and resends without the attachment", async () => {
		mocks.getMyReport.mockResolvedValue(detail(report(), 0));
		mocks.addReportSupplement
			.mockRejectedValueOnce(rejected)
			.mockResolvedValue(detail(report(), 1));
		renderDetail();
		fireEvent.click(await screen.findByRole("button", { name: "補充說明" }));
		fireEvent.change(screen.getByLabelText(/^說明/), {
			target: { value: "打好的內容" },
		});
		fireEvent.click(screen.getByRole("button", { name: "加附件" }));
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await waitFor(() =>
			expect(screen.getByTestId("evidence-error").textContent).toBe(
				"附件超過上限",
			),
		);
		expect((screen.getByLabelText(/^說明/) as HTMLTextAreaElement).value).toBe(
			"打好的內容",
		);
		expect(screen.getByText("附件數 1")).toBeTruthy();
		expect(mocks.getMyReport).toHaveBeenCalledTimes(1);
		fireEvent.click(screen.getByRole("button", { name: "移除附件" }));
		expect(screen.getByTestId("evidence-error").textContent).toBe("");
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await screen.findByText("已收到補充說明");
		expect(mocks.addReportSupplement.mock.calls[1][0]).toMatchObject({
			description: "打好的內容",
			evidenceStagedTokens: [],
		});
	});
});

describe("SupplementDialog category and request_id", () => {
	const PRODUCT = { kind: ReportTargetKind.PRODUCT, id: "p1" };

	async function open() {
		mocks.getMyReport.mockResolvedValue(detail(report({ target: PRODUCT }), 0));
		renderDetail();
		fireEvent.click(await screen.findByRole("button", { name: "補充說明" }));
	}
	const describeIt = (value: string) =>
		fireEvent.change(screen.getByLabelText(/^說明/), { target: { value } });
	const pick = (c: PolicyCategory | "") =>
		fireEvent.change(screen.getByLabelText(/類別/), {
			target: { value: String(c) },
		});
	const send = async (times: number) => {
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await waitFor(() =>
			expect(mocks.addReportSupplement).toHaveBeenCalledTimes(times),
		);
		await waitFor(() =>
			expect(
				screen
					.getByRole("button", { name: "送出補充說明" })
					.hasAttribute("disabled"),
			).toBe(false),
		);
	};
	const sent = (call: number) => mocks.addReportSupplement.mock.calls[call][0];

	it("defaults to the report's category and offers only those of the target", async () => {
		await open();
		const select = screen.getByLabelText(/類別/) as HTMLSelectElement;
		expect(select.value).toBe(String(PolicyCategory.FRAUD));
		const values = Array.from(select.options, (o) => o.value);
		expect(values).toContain(String(PolicyCategory.HATE));
		expect(values).not.toContain(String(PolicyCategory.PRIVACY));
	});

	it("does not submit without a category", async () => {
		await open();
		pick("");
		describeIt("內容");
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		await waitFor(() =>
			expect(screen.getByLabelText(/類別/).getAttribute("aria-invalid")).toBe(
				"true",
			),
		);
		expect(mocks.addReportSupplement).not.toHaveBeenCalled();
	});

	it("reuses the request_id on resend and renews it when the content changes", async () => {
		mocks.addReportSupplement.mockRejectedValue(
			serverError(Code.ResourceExhausted, "檢舉太頻繁，請稍後再試"),
		);
		await open();
		describeIt("內容");
		await send(1);
		expect(screen.getByRole("alert").textContent).toBe(
			"檢舉太頻繁，請稍後再試",
		);
		await send(2);
		expect(sent(1).requestId).toBe(sent(0).requestId);
		pick(PolicyCategory.COUNTERFEIT);
		await send(3);
		expect(sent(2).category).toBe(PolicyCategory.COUNTERFEIT);
		expect(sent(2).requestId).not.toBe(sent(1).requestId);
		describeIt("改過的內容");
		await send(4);
		expect(sent(3).requestId).not.toBe(sent(2).requestId);
	});

	it("shows the server's sentence when the case is already closed", async () => {
		mocks.addReportSupplement.mockRejectedValue(
			serverError(Code.FailedPrecondition, "這件檢舉已結案，無法再補充"),
		);
		await open();
		describeIt("內容");
		fireEvent.click(screen.getByRole("button", { name: "送出補充說明" }));
		expect(await screen.findByText("這件檢舉已結案，無法再補充")).toBeTruthy();
		await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
	});
});

describe("report.evidenceCount", () => {
	const en = createTranslator({
		locale: "en",
		messages: messagesFor("en"),
		namespace: "report",
	});
	it("pluralizes in en", () => {
		expect(en("evidenceCount", { count: 1 })).toBe("1 evidence photo attached");
		expect(en("evidenceCount", { count: 2 })).toBe(
			"2 evidence photos attached",
		);
	});
});
