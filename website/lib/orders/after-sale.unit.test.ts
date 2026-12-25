import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	AfterSaleSchema,
	NotReceivedReportStatus,
	OrderRefundSchema,
	OrderRefundState,
	OrderStatus,
	ReturnReason,
	ReturnRequestStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { describe, expect, it } from "vitest";
import {
	buyerActions,
	isFullyRefunded,
	minimumReturnRefundMinor,
	primaryRefund,
	refundableMinor,
	sellerActions,
	sellerMayRefund,
} from "./after-sale";

const NOW = Date.parse("2026-12-23T00:00:00Z");
const FUTURE = timestampFromDate(new Date("2026-12-25T00:00:00Z"));
const PAST = timestampFromDate(new Date("2026-12-22T00:00:00Z"));

const refund = (state: OrderRefundState, units = 100) =>
	create(OrderRefundSchema, {
		state,
		amount: { currencyCode: "TWD", units: BigInt(units) },
	});

const returned = (
	status: ReturnRequestStatus,
	extra: Record<string, unknown> = {},
) =>
	create(AfterSaleSchema, {
		id: "1",
		detail: {
			case: "returnRequest",
			value: {
				status,
				reason: ReturnReason.CHANGE_OF_MIND,
				respondDueAt: FUTURE,
				shipBackDueAt: FUTURE,
				confirmDueAt: FUTURE,
				...extra,
			},
		},
	});

const report = (status: NotReceivedReportStatus) =>
	create(AfterSaleSchema, {
		id: "2",
		detail: {
			case: "notReceivedReport",
			value: { status, respondDueAt: FUTURE },
		},
	});

const enabled = (actions: object) =>
	Object.entries(actions)
		.filter(([, on]) => on)
		.map(([name]) => name);

const seller = (entry: ReturnType<typeof returned>, canHandle = true) =>
	enabled(sellerActions(entry, { canHandle, now: NOW }));

describe("a refund that was canceled", () => {
	const revoked = refund(OrderRefundState.REVOKED, 100);
	const done = refund(OrderRefundState.REFUNDED, 40);
	const payable = create(OrderRefundSchema, {
		amount: { currencyCode: "TWD", units: BigInt(100) },
	}).amount;

	it("is not counted as refunded money", () => {
		expect(refundableMinor(payable, [revoked, done])).toBe(
			refundableMinor(payable, [done]),
		);
		expect(isFullyRefunded(payable, [revoked])).toBe(false);
	});
});

describe("the refund that needs attention", () => {
	const done = refund(OrderRefundState.REFUNDED);
	const running = refund(OrderRefundState.IN_PROGRESS);
	const stuck = refund(OrderRefundState.NOT_COMPLETED);

	it("prefers not completed, then in progress, then refunded", () => {
		expect(primaryRefund([done, running, stuck])).toBe(stuck);
		expect(primaryRefund([done, running])).toBe(running);
		expect(primaryRefund([done])).toBe(done);
		expect(primaryRefund([])).toBeUndefined();
	});

	it("counts the order as fully refunded only when the refunds reach the payable amount", () => {
		const payable = { currencyCode: "TWD", units: BigInt(200), nanos: 0 };
		expect(isFullyRefunded(payable, [done])).toBe(false);
		expect(isFullyRefunded(payable, [done, done])).toBe(true);
		expect(refundableMinor(payable, [done])).toBe(BigInt(100));
	});

	it("rounds the smallest partial refund up on an odd amount", () => {
		expect(minimumReturnRefundMinor(BigInt(101))).toBe(BigInt(51));
		expect(minimumReturnRefundMinor(BigInt(100))).toBe(BigInt(50));
	});
});

describe("what each side can do", () => {
	it("lets the buyer withdraw while waiting and ship back once approved, until the deadline", () => {
		const act = (entry: ReturnType<typeof returned>) =>
			enabled(buyerActions(entry, NOW));
		expect(act(returned(ReturnRequestStatus.REQUESTED))).toEqual(["withdraw"]);
		expect(act(returned(ReturnRequestStatus.APPROVED))).toEqual(["shipBack"]);
		expect(
			act(returned(ReturnRequestStatus.APPROVED, { shipBackDueAt: PAST })),
		).toEqual([]);
		expect(act(returned(ReturnRequestStatus.SHIPPED_BACK))).toEqual([]);
		expect(act(report(NotReceivedReportStatus.REPORTED))).toEqual(["withdraw"]);
	});

	it("offers reject only for change of mind and other reasons", () => {
		expect(seller(returned(ReturnRequestStatus.REQUESTED))).toEqual([
			"approveReturn",
			"refundWithoutReturn",
			"rejectReturn",
		]);
		expect(
			seller(
				returned(ReturnRequestStatus.REQUESTED, {
					reason: ReturnReason.DEFECTIVE,
				}),
			),
		).toEqual(["approveReturn", "refundWithoutReturn"]);
	});

	it("offers receipt and one extension after the goods are shipped back", () => {
		expect(seller(returned(ReturnRequestStatus.SHIPPED_BACK))).toEqual([
			"confirmReceipt",
			"extendConfirmation",
		]);
		expect(
			seller(
				returned(ReturnRequestStatus.SHIPPED_BACK, { confirmExtendedAt: PAST }),
			),
		).toEqual(["confirmReceipt"]);
		expect(
			seller(
				returned(ReturnRequestStatus.SHIPPED_BACK, { confirmDueAt: PAST }),
			),
		).toEqual([]);
	});

	it("offers nothing when the viewer cannot handle after-sales, as when delegated", () => {
		for (const entry of [
			returned(ReturnRequestStatus.REQUESTED),
			returned(ReturnRequestStatus.SHIPPED_BACK),
			report(NotReceivedReportStatus.REPORTED),
		]) {
			expect(seller(entry, false)).toEqual([]);
		}
		expect(seller(report(NotReceivedReportStatus.REPORTED))).toEqual([
			"approveNotReceived",
			"rejectNotReceived",
		]);
	});
});

describe("seller-initiated refund entry", () => {
	const order = (
		over: Partial<Parameters<typeof sellerMayRefund>[0]> = {},
	) => ({
		status: OrderStatus.SHIPPED,
		amounts: {
			payableAmount: { currencyCode: "TWD", units: BigInt(200), nanos: 0 },
		},
		refunds: [],
		afterSales: [],
		...over,
	});
	const may = (
		over: Partial<Parameters<typeof sellerMayRefund>[0]> = {},
		canHandle = true,
	) => sellerMayRefund(order(over), { canHandle });

	it("shows only on a shipped order with money left and no open case", () => {
		expect(may()).toBe(true);
		expect(may({ status: OrderStatus.PAID })).toBe(false);
		expect(may({ status: OrderStatus.COMPLETED })).toBe(false);
		expect(may({}, false)).toBe(false);
		expect(may({ afterSales: [returned(ReturnRequestStatus.REQUESTED)] })).toBe(
			false,
		);
		expect(may({ afterSales: [returned(ReturnRequestStatus.REJECTED)] })).toBe(
			true,
		);
		const half = refund(OrderRefundState.REFUNDED);
		expect(may({ refunds: [half] })).toBe(true);
		expect(may({ refunds: [half, half] })).toBe(false);
	});
});
