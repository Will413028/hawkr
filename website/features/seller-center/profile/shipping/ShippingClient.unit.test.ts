// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	BadRequestSchema,
	ErrorInfoSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	act,
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ShippingClient from "./ShippingClient";

const mocks = vi.hoisted(() => ({
	getMyShippingFee: vi.fn(),
	saveMyShippingFee: vi.fn(),
}));

vi.mock("@/lib/connect/seller", () => ({
	sellerAppClient: () => ({
		getMyShippingFee: mocks.getMyShippingFee,
		saveMyShippingFee: mocks.saveMyShippingFee,
	}),
}));
vi.mock("@/lib/hooks/useQueryIdentity", () => ({
	useQueryIdentity: () => "acct-1",
}));
vi.mock("@/lib/i18n/ui-text", () => ({
	useDefaultErrorText: () => () => "一般錯誤",
}));
vi.mock("next-intl", () => ({
	useTranslations:
		() =>
		(
			key: string,
			values?: { days?: number; flatFee?: string; threshold?: string },
		) => {
			const messages: Record<string, string> = {
				title: "運費設定",
				loading: "載入中",
				loadFailed: "無法載入",
				retry: "重新載入",
				flatFee: "固定運費（每筆訂單）NT$",
				threshold: "免運門檻（選填）NT$",
				thresholdHelp: "商品小計達到門檻免運；運費 0 時不能設",
				handlingDays: "處理天數",
				handlingDaysHelp: "付款後幾天內出貨",
				days: `${values?.days ?? 3} 天`,
				save: "儲存",
				configured: "已設定運費",
				versionConflict: "運費設定已被其他裝置更新，請對照最新內容後再儲存。",
				latestWithThreshold: `目前最新：NT$${values?.flatFee}／滿 NT$${values?.threshold} 免運／${values?.days} 天`,
				latestWithoutThreshold: `目前最新：NT$${values?.flatFee}／${values?.days} 天`,
				latestUnconfigured: "目前最新：尚未設定運費",
			};
			return messages[key] ?? key;
		},
}));

function renderPage() {
	return render(
		React.createElement(
			React.StrictMode,
			null,
			React.createElement(ShippingClient),
		),
		{
			wrapper: ({ children }) => {
				const client = new QueryClient({
					defaultOptions: { queries: { retry: false } },
				});
				return React.createElement(QueryClientProvider, { client }, children);
			},
		},
	);
}

beforeEach(() => {
	Object.defineProperty(HTMLElement.prototype, "scrollIntoView", {
		configurable: true,
		value: vi.fn(),
	});
	mocks.getMyShippingFee.mockReset();
	mocks.saveMyShippingFee.mockReset();
	mocks.getMyShippingFee.mockRejectedValue(
		new ConnectError("missing", Code.NotFound, undefined, [
			{
				desc: ErrorInfoSchema,
				value: {
					reason: ErrorReason[ErrorReason.SHIPPING_FEE_NOT_CONFIGURED],
					domain: "hawkr",
				},
			},
		]),
	);
});

afterEach(() => cleanup());

describe("shipping fee settings", () => {
	it("uses blank fee fields and three handling days only for SHIPPING_FEE_NOT_CONFIGURED", async () => {
		renderPage();
		await screen.findByRole("button", { name: "儲存" });
		expect(
			(screen.getByLabelText("固定運費（每筆訂單）NT$") as HTMLInputElement)
				.value,
		).toBe("");
		expect(
			(screen.getByLabelText("免運門檻（選填）NT$") as HTMLInputElement).value,
		).toBe("");
		expect(screen.getByRole("button", { name: /3 天/ })).toBeTruthy();
	});

	it("shows the normal load error for not_found with another reason", async () => {
		mocks.getMyShippingFee.mockRejectedValue(
			new ConnectError("missing", Code.NotFound),
		);
		renderPage();
		expect(await screen.findByText("無法載入")).toBeTruthy();
		expect(screen.queryByRole("button", { name: "儲存" })).toBeNull();
	});

	it("does not allow a free-shipping threshold when the flat fee is zero", async () => {
		renderPage();
		await screen.findByRole("button", { name: "儲存" });
		fireEvent.change(screen.getByLabelText("固定運費（每筆訂單）NT$"), {
			target: { value: "0" },
		});
		fireEvent.change(screen.getByLabelText("免運門檻（選填）NT$"), {
			target: { value: "500" },
		});
		expect(screen.getByRole("button", { name: "儲存" })).toHaveProperty(
			"disabled",
			true,
		);
	});

	it("sends handling_days and shows the server field violation text", async () => {
		mocks.saveMyShippingFee.mockRejectedValue(
			new ConnectError("invalid", Code.InvalidArgument, undefined, [
				{
					desc: BadRequestSchema,
					value: create(BadRequestSchema, {
						fieldViolations: [
							{
								field: "settings.flat_fee",
								localizedMessage: {
									locale: "zh-TW",
									message: "伺服器欄位錯誤",
								},
							},
						],
					}),
				},
			]),
		);
		renderPage();
		await screen.findByRole("button", { name: "儲存" });
		fireEvent.change(screen.getByLabelText("固定運費（每筆訂單）NT$"), {
			target: { value: "60" },
		});
		fireEvent.click(screen.getByRole("button", { name: /3 天/ }));
		fireEvent.click(screen.getByRole("option", { name: "5 天" }));
		await act(async () => {
			fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		});
		await waitFor(() => expect(mocks.saveMyShippingFee).toHaveBeenCalledOnce());
		const payload = mocks.saveMyShippingFee.mock.calls[0]?.[0];
		expect(payload.settings.flatFee).toBe(BigInt(60));
		expect(payload.settings.handlingDays).toBe(5);
		expect(screen.getByText("伺服器欄位錯誤")).toBeTruthy();
		expect(screen.queryByText("一般錯誤")).toBeNull();
	});

	it("keeps typed values and compares latest values after a version conflict", async () => {
		const latest = {
			flatFee: BigInt(80),
			handlingDays: 4,
			etag: "etag-latest",
		};
		mocks.getMyShippingFee
			.mockResolvedValueOnce({
				settings: {
					flatFee: BigInt(50),
					freeShippingThreshold: BigInt(1000),
					handlingDays: 2,
					etag: "etag-old",
				},
			})
			.mockResolvedValueOnce({ settings: latest });
		mocks.saveMyShippingFee
			.mockRejectedValueOnce(
				new ConnectError("conflict", Code.Aborted, undefined, [
					{
						desc: ErrorInfoSchema,
						value: {
							reason: ErrorReason[ErrorReason.VERSION_CONFLICT],
							domain: "hawkr",
						},
					},
				]),
			)
			.mockResolvedValueOnce({ settings: latest });
		renderPage();
		await screen.findByRole("button", { name: "儲存" });
		fireEvent.change(screen.getByLabelText("固定運費（每筆訂單）NT$"), {
			target: { value: "70" },
		});
		await act(async () => {
			fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		});

		expect(
			await screen.findByText(
				"運費設定已被其他裝置更新，請對照最新內容後再儲存。",
			),
		).toBeTruthy();
		expect(screen.getByText("目前最新：NT$80／4 天")).toBeTruthy();
		expect(
			(screen.getByLabelText("固定運費（每筆訂單）NT$") as HTMLInputElement)
				.value,
		).toBe("70");
		expect(
			(screen.getByLabelText("免運門檻（選填）NT$") as HTMLInputElement).value,
		).toBe("1000");
		expect(screen.getByRole("button", { name: /2 天/ })).toBeTruthy();

		await act(async () => {
			fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		});
		await waitFor(() =>
			expect(mocks.saveMyShippingFee).toHaveBeenCalledTimes(2),
		);
		const request = mocks.saveMyShippingFee.mock.calls[1]?.[0];
		expect(request.settings.flatFee).toBe(BigInt(70));
		expect(request.settings.freeShippingThreshold).toBe(BigInt(1000));
		expect(request.settings.handlingDays).toBe(2);
		expect(request.settings.etag).toBe("etag-latest");
	});

	it("shows the general load error when the conflict comparison cannot reload", async () => {
		mocks.getMyShippingFee
			.mockResolvedValueOnce({
				settings: {
					flatFee: BigInt(50),
					handlingDays: 2,
					etag: "etag-old",
				},
			})
			.mockRejectedValueOnce(new ConnectError("offline", Code.Internal));
		mocks.saveMyShippingFee.mockRejectedValueOnce(
			new ConnectError("conflict", Code.Aborted, undefined, [
				{
					desc: ErrorInfoSchema,
					value: {
						reason: ErrorReason[ErrorReason.VERSION_CONFLICT],
						domain: "hawkr",
					},
				},
			]),
		);
		renderPage();
		await screen.findByRole("button", { name: "儲存" });
		fireEvent.change(screen.getByLabelText("固定運費（每筆訂單）NT$"), {
			target: { value: "70" },
		});
		await act(async () => {
			fireEvent.click(screen.getByRole("button", { name: "儲存" }));
		});

		expect(await screen.findByText("無法載入")).toBeTruthy();
		expect(
			screen.queryByText("運費設定已被其他裝置更新，請對照最新內容後再儲存。"),
		).toBeNull();
		expect(
			(screen.getByLabelText("固定運費（每筆訂單）NT$") as HTMLInputElement)
				.value,
		).toBe("70");
	});
});
