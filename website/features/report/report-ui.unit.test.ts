// @vitest-environment jsdom

import { Code, ConnectError } from "@connectrpc/connect";
import {
	BadRequestSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { messagesFor } from "@/lib/intl/config";
import { queryKeys } from "@/lib/query/keys";

const mocks = vi.hoisted(() => ({
	status: "guest",
	openLogin: vi.fn(),
	submitReport: vi.fn(),
	sellerSelf: null as null | { store: { id: string; storeCode: string } },
	invalidate: vi.fn(),
}));
vi.mock("@tanstack/react-query", async (importOriginal) => ({
	...(await importOriginal<typeof import("@tanstack/react-query")>()),
	useQueryClient: () => ({ invalidateQueries: mocks.invalidate }),
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => ({ accountId: "1", activeRole: "buyer" }),
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({
		data: mocks.sellerSelf,
		loading: false,
		error: null,
	}),
}));

vi.mock("@/lib/auth/context", () => ({
	useAuth: () => ({ status: mocks.status, activeRole: null }),
}));
vi.mock("@/lib/state/use-login-required-overlay", () => ({
	useLoginRequiredOverlay: () => mocks.openLogin,
}));
vi.mock("./api", () => ({ submitReport: mocks.submitReport }));

let uploaderProps: {
	value: unknown[];
	onChange: (v: unknown[]) => void;
	onUploadingChange: (v: boolean) => void;
};
vi.mock("@/features/after-sales/components/AfterSalePhotoUploader", () => ({
	uploadPublicPhoto: vi.fn(),
	default: (props: typeof uploaderProps) => {
		uploaderProps = props;
		return null;
	},
}));

import ReportDialog from "./ReportDialog";
import ReportMenu from "./ReportMenu";

function wrap(node: React.ReactNode) {
	return React.createElement(NextIntlClientProvider, {
		locale: "zh-TW",
		messages: messagesFor("zh-TW"),
		children: node,
	});
}

const dialogEl = (open: boolean, onClose: () => void) =>
	React.createElement(ReportDialog, { open, onClose, storeId: "s1" });
const renderDialog = (onClose: () => void) =>
	render(wrap(dialogEl(true, onClose)));
function fillValid() {
	fireEvent.change(screen.getByLabelText(/類別/), {
		target: { value: String(PolicyCategory.FRAUD) },
	});
	fireEvent.change(screen.getByLabelText(/說明/), { target: { value: "x" } });
}

afterEach(() => {
	cleanup();
	vi.clearAllMocks();
	mocks.status = "guest";
	mocks.sellerSelf = null;
});

describe("ReportMenu", () => {
	it("guest clicking 檢舉 opens the login-required flow, not the form", () => {
		render(wrap(React.createElement(ReportMenu, { storeId: "s1" })));
		fireEvent.click(screen.getByRole("button", { name: "更多動作" }));
		fireEvent.click(screen.getByRole("menuitem", { name: "檢舉" }));
		expect(mocks.openLogin).toHaveBeenCalledTimes(1);
		expect(screen.queryByRole("dialog")).toBeNull();
	});

	it("is hidden on the viewer's own store", () => {
		mocks.sellerSelf = { store: { id: "s1", storeCode: "code1" } };
		render(wrap(React.createElement(ReportMenu, { storeId: "s1" })));
		expect(screen.queryByRole("button", { name: "更多動作" })).toBeNull();
	});

	it("signed-in buyer gets the form", () => {
		mocks.status = "signedIn";
		render(wrap(React.createElement(ReportMenu, { storeId: "s1" })));
		fireEvent.click(screen.getByRole("button", { name: "更多動作" }));
		fireEvent.click(screen.getByRole("menuitem", { name: "檢舉" }));
		expect(mocks.openLogin).not.toHaveBeenCalled();
		expect(screen.getByRole("dialog")).toBeTruthy();
	});
});

describe("ReportDialog", () => {
	const product = () =>
		render(
			wrap(
				React.createElement(ReportDialog, {
					open: true,
					onClose: () => {},
					storeId: "s1",
					product: { id: "p1", name: "蘋果" },
				}),
			),
		);
	const sent = (call: number) => mocks.submitReport.mock.calls[call][0];
	const send = async (times: number) => {
		fireEvent.click(screen.getByRole("button", { name: "送出檢舉" }));
		await waitFor(() =>
			expect(mocks.submitReport).toHaveBeenCalledTimes(times),
		);
		await waitFor(() =>
			expect(screen.queryByRole("button", { name: /送出中/ })).toBeNull(),
		);
	};

	it("reports a product as a PRODUCT target and says the supplement was received", async () => {
		mocks.submitReport.mockResolvedValue({ supplemented: true });
		product();
		expect(screen.getByText("檢舉商品：蘋果")).toBeTruthy();
		fillValid();
		await send(1);
		expect(sent(0)).toEqual({
			target: { kind: ReportTargetKind.PRODUCT, id: "p1" },
			category: PolicyCategory.FRAUD,
			description: "x",
			orderNo: "",
			evidenceStagedTokens: [],
			requestId: expect.stringMatching(/^[0-9a-f-]{36}$/),
		});
		expect(screen.getByText("已收到補充說明")).toBeTruthy();
		expect(screen.queryByText(/已收到檢舉/)).toBeNull();
	});

	it("says the supplement was received for a store report too", async () => {
		mocks.submitReport.mockResolvedValue({ supplemented: true });
		renderDialog(vi.fn());
		fillValid();
		await send(1);
		expect(screen.getByText("已收到補充說明")).toBeTruthy();
	});

	it("reports a store as a STORE target", async () => {
		mocks.submitReport.mockResolvedValue({ supplemented: false });
		renderDialog(vi.fn());
		fillValid();
		await send(1);
		expect(sent(0).target).toEqual({ kind: ReportTargetKind.STORE, id: "s1" });
	});

	it("offers the categories that apply to the target", () => {
		const values = () =>
			Array.from(
				(screen.getByLabelText(/類別/) as HTMLSelectElement).options,
				(o) => o.value,
			);
		renderDialog(vi.fn());
		expect(values()).toContain(String(PolicyCategory.PRIVACY));
		expect(values()).toContain(String(PolicyCategory.SPAM));
		cleanup();
		product();
		expect(values()).not.toContain(String(PolicyCategory.PRIVACY));
		expect(values()).not.toContain(String(PolicyCategory.SPAM));
		expect(values()).toContain(String(PolicyCategory.HATE));
	});

	it("reuses the request_id on resend, renews it on a change, and shows the rate limit sentence", async () => {
		mocks.submitReport.mockRejectedValue(
			new ConnectError("slow", Code.ResourceExhausted, undefined, [
				{
					desc: LocalizedMessageSchema,
					value: { locale: "zh-TW", message: "檢舉太頻繁，請稍後再試" },
				},
			]),
		);
		renderDialog(vi.fn());
		fillValid();
		await send(1);
		expect(screen.getByRole("alert").textContent).toBe(
			"檢舉太頻繁，請稍後再試",
		);
		await send(2);
		expect(sent(1).requestId).toBe(sent(0).requestId);
		fireEvent.change(screen.getByLabelText(/訂單編號/), {
			target: { value: "A001" },
		});
		await send(3);
		expect(sent(2).requestId).not.toBe(sent(1).requestId);
		act(() => uploaderProps.onUploadingChange(true));
		act(() => {
			uploaderProps.onChange([{ token: "t1", previewUrl: "u" }]);
			uploaderProps.onUploadingChange(false);
		});
		await send(4);
		expect(sent(3).evidenceStagedTokens).toEqual(["t1"]);
		expect(sent(3).requestId).not.toBe(sent(2).requestId);
	});

	it("invalidates the my-reports key prefix after a successful submit", async () => {
		mocks.submitReport.mockResolvedValue({ supplemented: true });
		renderDialog(vi.fn());
		fillValid();
		fireEvent.click(screen.getByRole("button", { name: "送出檢舉" }));
		await waitFor(() => expect(mocks.invalidate).toHaveBeenCalledTimes(1));
		expect(mocks.invalidate).toHaveBeenCalledWith({
			queryKey: queryKeys.buyer.myReports({
				accountId: "1",
				activeRole: "buyer",
			}),
		});
	});

	it("shows the received text when not supplemented", async () => {
		mocks.submitReport.mockResolvedValue({ supplemented: false });
		render(
			wrap(
				React.createElement(ReportDialog, {
					open: true,
					onClose: () => {},
					storeId: "s1",
				}),
			),
		);
		fireEvent.change(screen.getByLabelText(/類別/), {
			target: { value: String(PolicyCategory.FRAUD) },
		});
		fireEvent.change(screen.getByLabelText(/說明/), { target: { value: "x" } });
		fireEvent.click(screen.getByRole("button", { name: "送出檢舉" }));
		await waitFor(() =>
			expect(
				screen.getByText("已收到檢舉，處理結果可在「我的檢舉」查看"),
			).toBeTruthy(),
		);
	});

	it("shows a field violation that no rendered field matches in the alert", async () => {
		mocks.submitReport.mockRejectedValue(
			new ConnectError("bad", Code.InvalidArgument, undefined, [
				{
					desc: BadRequestSchema,
					value: {
						fieldViolations: [
							{
								field: "store_id",
								description: "own store",
								localizedMessage: {
									locale: "zh-TW",
									message: "不能檢舉自己的店家",
								},
							},
						],
					},
				},
			]),
		);
		renderDialog(vi.fn());
		fillValid();
		fireEvent.click(screen.getByRole("button", { name: "送出檢舉" }));
		await waitFor(() =>
			expect(screen.getByRole("alert").textContent).toContain(
				"不能檢舉自己的店家",
			),
		);
	});

	it("ignores a photo upload that finishes after close and reopen", async () => {
		const onClose = vi.fn();
		const view = renderDialog(onClose);
		act(() => uploaderProps.onUploadingChange(true));
		fireEvent.click(screen.getByRole("button", { name: "取消" }));
		expect(onClose).not.toHaveBeenCalled();
		view.rerender(wrap(dialogEl(false, onClose)));
		view.rerender(wrap(dialogEl(true, onClose)));
		act(() => {
			uploaderProps.onChange([{ token: "t1", previewUrl: "u" }]);
			uploaderProps.onUploadingChange(false);
		});
		expect(uploaderProps.value).toEqual([]);
	});
});
