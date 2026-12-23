// @vitest-environment jsdom

import { create } from "@bufbuild/protobuf";
import {
	AfterSaleSchema,
	Carrier,
	ReturnReason,
	ReturnRequestStatus,
	ReturnShippingPayer,
	SellerOrderSchema,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import * as React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const env = vi.hoisted(() => ({
	entry: undefined as unknown,
	approve: vi.fn(),
	ship: vi.fn(),
	upload: vi.fn(),
}));
vi.mock("@/components/shared/Link", () => ({
	default: ({ children }: { children: React.ReactNode }) =>
		React.createElement("a", null, children),
}));
vi.mock("@/components/shared/SellerPageShell", () => ({
	SellerPageShell: ({ children }: { children: React.ReactNode }) =>
		React.createElement("div", null, children),
}));
vi.mock("@/features/after-sales/evidenceUpload", () => ({
	uploadAfterSaleEvidence: vi.fn(),
	uploadReturnLabel: env.upload,
}));
vi.mock("@/lib/hooks/useSellerSelf", () => ({
	useSellerSelf: () => ({
		data: {
			store: {
				contactName: "王小明",
				contactMobile: "0912345678",
				address: {
					regionCode: "TW",
					administrativeArea: "63000",
					locality: "63000050",
					addressLines: ["測試路1號"],
				},
			},
		},
	}),
}));
vi.mock("@/lib/hooks/useAfterSales", () => ({
	useBuyerAfterSale: () => ({
		afterSale: env.entry,
		loading: false,
		error: null,
		retry: vi.fn(),
	}),
	useAfterSaleCapability: () => ({
		canHandle: true,
		suspended: false,
		delegated: false,
	}),
	useRefreshBuyerAfterSales: () => vi.fn(),
	useRefreshSellerAfterSales: () => vi.fn(),
	useWithdrawAfterSale: () => ({ reset: vi.fn() }),
	useShipReturn: () => ({ mutate: env.ship, reset: vi.fn(), error: null }),
	useExtendReturnConfirmation: () => ({ reset: vi.fn(), error: null }),
	useApproveReturnRequest: () => ({
		mutate: env.approve,
		reset: vi.fn(),
		error: null,
		isPending: false,
		isSuccess: false,
	}),
}));

import AfterSaleDetailClient from "@/features/account/screens/after-sales/AfterSaleDetailClient";
import { ApproveReturnDialog } from "@/features/seller-center/orders/AfterSaleDialogs";
import AfterSaleSellerSection from "@/features/seller-center/orders/AfterSaleSellerSection";
import zhTW from "@/messages/zh-TW.json";
import { IntlTestWrapper } from "@/tests/mocks/intl-test-wrapper";

const t = zhTW.afterSales;
const LABEL_URL = "/api/files/app/after_sale_evidence/e9";
const FUTURE = { seconds: BigInt(4_000_000_000) };

beforeEach(() => {
	Element.prototype.scrollIntoView = vi.fn();
	env.approve.mockReset();
	env.ship.mockReset();
	env.upload.mockReset();
	env.upload.mockResolvedValue({
		token: "staged-label",
		previewUrl: "blob:label",
		kind: "pdf",
	});
});
afterEach(cleanup);

const mount = (element: React.ReactElement) =>
	render(
		React.createElement(
			IntlTestWrapper,
			null,
			React.createElement(
				QueryClientProvider,
				{ client: new QueryClient() },
				element,
			),
		),
	);

const openDialog = (reason: ReturnReason) =>
	mount(
		React.createElement(ApproveReturnDialog, {
			returnRequestId: "1",
			reason,
			onClose: vi.fn(),
		}),
	);

const approve = () =>
	fireEvent.click(screen.getByRole("button", { name: "同意退貨" }));

async function fillLabel() {
	const input = document.querySelector<HTMLInputElement>('input[type="file"]');
	if (!input) throw new Error("no file input");
	fireEvent.change(input, {
		target: {
			files: [new File(["x"], "label.pdf", { type: "application/pdf" })],
		},
	});
	await screen.findByText("PDF 已上傳");
	fireEvent.click(screen.getByRole("button", { name: /物流公司/ }));
	fireEvent.click(screen.getByRole("option", { name: "黑貓宅急便" }));
	fireEvent.change(screen.getByLabelText(t.trackingNo), {
		target: { value: "LABEL-1" },
	});
}

describe("approving a return", () => {
	it("requires a label file, a carrier and a tracking number when the seller pays", () => {
		openDialog(ReturnReason.DEFECTIVE);
		approve();
		expect(screen.getByText(t.returnLabelRequired)).toBeTruthy();
		expect(screen.getByText(t.carrierRequired)).toBeTruthy();
		expect(screen.getByText(t.trackingRequired)).toBeTruthy();
		expect(env.approve).not.toHaveBeenCalled();
	});

	it("still requires the file when the carrier and tracking number are filled", async () => {
		openDialog(ReturnReason.DEFECTIVE);
		fireEvent.click(screen.getByRole("button", { name: /物流公司/ }));
		fireEvent.click(screen.getByRole("option", { name: "黑貓宅急便" }));
		fireEvent.change(screen.getByLabelText(t.trackingNo), {
			target: { value: "LABEL-1" },
		});
		approve();
		expect(screen.getByText(t.returnLabelRequired)).toBeTruthy();
		expect(env.approve).not.toHaveBeenCalled();
	});

	it("sends the staged label with its shipment", async () => {
		openDialog(ReturnReason.DEFECTIVE);
		await fillLabel();
		approve();
		await waitFor(() => expect(env.approve).toHaveBeenCalled());
		expect(env.approve.mock.calls[0]?.[0]).toMatchObject({
			returnRequestId: "1",
			shippingPayer: ReturnShippingPayer.SELLER,
			returnLabel: {
				stagedToken: "staged-label",
				carrier: Carrier.BLACK_CAT,
				carrierName: "",
				trackingNo: "LABEL-1",
			},
		});
	});

	it("drops the label once the buyer is chosen to pay", async () => {
		openDialog(ReturnReason.CHANGE_OF_MIND);
		await fillLabel();
		fireEvent.click(screen.getByRole("radio", { name: "買家負擔" }));
		expect(screen.queryByText(t.returnLabel)).toBeNull();
		expect(document.querySelector('input[type="file"]')).toBeNull();
		approve();
		const sent = env.approve.mock.calls[0]?.[0];
		expect(sent.shippingPayer).toBe(ReturnShippingPayer.BUYER);
		expect(sent.returnLabel).toBeUndefined();
	});
});

const returnEntry = (value: object) =>
	create(AfterSaleSchema, {
		id: "1",
		orderNo: "O1",
		detail: { case: "returnRequest", value },
	});

const approved = (extra: object) =>
	returnEntry({
		status: ReturnRequestStatus.APPROVED,
		reason: ReturnReason.DEFECTIVE,
		shipBackDueAt: FUTURE,
		returnAddress: { receiverName: "王小明" },
		...extra,
	});

const buyer = () =>
	mount(React.createElement(AfterSaleDetailClient, { afterSaleId: "1" }));

const seller = (entry: ReturnType<typeof returnEntry>) =>
	mount(
		React.createElement(AfterSaleSellerSection, {
			order: create(SellerOrderSchema, { orderNo: "O1", afterSales: [entry] }),
		}),
	);

const labelled = {
	shippingPayer: ReturnShippingPayer.SELLER,
	returnLabelUrl: LABEL_URL,
	returnCarrier: Carrier.BLACK_CAT,
	returnTrackingNo: "LABEL-1",
};

describe("the buyer sends the return", () => {
	it("downloads the label and only confirms the shipment", () => {
		env.entry = approved(labelled);
		buyer();
		expect(screen.getByText("運費：賣家負擔")).toBeTruthy();
		expect(
			screen
				.getByRole("link", { name: t.downloadReturnLabel })
				.getAttribute("href"),
		).toBe(LABEL_URL);
		expect(screen.getByText(/黑貓宅急便 LABEL-1/)).toBeTruthy();
		expect(screen.queryByRole("button", { name: /物流公司/ })).toBeNull();
		expect(screen.queryByLabelText(t.trackingNo)).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "我已寄出" }));
		expect(env.ship).toHaveBeenCalledWith({ returnRequestId: "1" });
	});

	it("fills in the shipment when there is no label", () => {
		env.entry = approved({ shippingPayer: ReturnShippingPayer.BUYER });
		buyer();
		expect(screen.getByText("運費：買家負擔")).toBeTruthy();
		expect(
			screen.queryByRole("link", { name: t.downloadReturnLabel }),
		).toBeNull();
		expect(screen.getByLabelText(t.trackingNo)).toBeTruthy();
		fireEvent.click(screen.getByRole("button", { name: "我已寄出" }));
		expect(env.ship).not.toHaveBeenCalled();
	});
});

describe("the deadline text follows the return reason", () => {
	const waiting = (reason: ReturnReason) =>
		returnEntry({
			status: ReturnRequestStatus.REQUESTED,
			reason,
			respondDueAt: FUTURE,
		});

	it.each([
		ReturnReason.DEFECTIVE,
		ReturnReason.WRONG_ITEM,
		ReturnReason.NOT_AS_DESCRIBED,
	])("promises a refund without return for reason %s", (reason) => {
		env.entry = waiting(reason);
		buyer();
		expect(screen.getByText(/逾時將直接全額退款，不用寄回/)).toBeTruthy();
		cleanup();
		seller(waiting(reason));
		expect(screen.getByText(/逾時將直接全額退款，買家不用寄回/)).toBeTruthy();
	});

	it.each([ReturnReason.CHANGE_OF_MIND, ReturnReason.OTHER])(
		"treats silence as approval with the buyer paying for reason %s",
		(reason) => {
			env.entry = waiting(reason);
			buyer();
			expect(screen.getByText(/逾時視為同意，寄回運費由你負擔/)).toBeTruthy();
			cleanup();
			seller(waiting(reason));
			expect(screen.getByText(/逾時視為同意，寄回運費由買家負擔/)).toBeTruthy();
		},
	);
});

describe("the seller after approving", () => {
	it("sees the label link and shipment, and the label is not a photo", () => {
		seller(approved(labelled));
		expect(
			screen
				.getByRole("link", { name: t.downloadReturnLabel })
				.getAttribute("href"),
		).toBe(LABEL_URL);
		expect(screen.getByText(/黑貓宅急便 LABEL-1/)).toBeTruthy();
		expect(screen.queryByRole("img")).toBeNull();
	});

	it("sees the shipment without a link when the server gives none", () => {
		seller(approved({ ...labelled, returnLabelUrl: "" }));
		expect(
			screen.queryByRole("link", { name: t.downloadReturnLabel }),
		).toBeNull();
		expect(screen.getByText(/黑貓宅急便 LABEL-1/)).toBeTruthy();
	});
});
