import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	BlockedSettlementSchema,
	PaymentMovementSchema,
	PaymentOrderSchema,
	PaymentRefundSchema,
	PaymentSchema,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import {
	PaymentMovementKind,
	PaymentMovementStatus,
	PaymentRefundStatus,
	PaymentStatus,
	SettlementBlockedReason,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	BLOCKED_REASON_OPTIONS,
	blockedReasonText,
	blockedRow,
	DEFAULT_BLOCKED_FILTERS,
	DEFAULT_MOVEMENT_FILTERS,
	DEFAULT_PAYMENT_FILTERS,
	DEFAULT_REFUND_FILTERS,
	listBlockedSettlementsRequest,
	listPaymentMovementsRequest,
	listPaymentRefundsRequest,
	listPaymentsRequest,
	movementRow,
	outstandingText,
	PAYMENT_STATUS_OPTIONS,
	paymentRow,
	refundRow,
} from "../src/app/admin/anomalies/payment-lists";
import { currentToken, firstPage, nextPage } from "../src/lib/keyset-pages";

test("selecting ANOMALY sends that status; all sends none", () => {
	const anomaly = listPaymentsRequest(
		{ status: PaymentStatus.ANOMALY, orderNo: "" },
		"",
	);
	assert.equal(anomaly.status, PaymentStatus.ANOMALY);
	const all = listPaymentsRequest(
		{ status: PaymentStatus.UNSPECIFIED, orderNo: "O1" },
		"",
	);
	assert.equal(all.status, undefined);
	assert.equal(all.orderNo, "O1");
});

test("default payment filter is ANOMALY and options exclude UNSPECIFIED, leading with ANOMALY and CREATE_FAILED", () => {
	assert.equal(DEFAULT_PAYMENT_FILTERS.status, PaymentStatus.ANOMALY);
	assert.deepEqual(PAYMENT_STATUS_OPTIONS.slice(0, 2), [
		PaymentStatus.ANOMALY,
		PaymentStatus.CREATE_FAILED,
	]);
	assert.equal(
		PAYMENT_STATUS_OPTIONS.includes(PaymentStatus.UNSPECIFIED),
		false,
	);
	assert.equal(PAYMENT_STATUS_OPTIONS.length, 7);
});

test("refund anomaly_only follows the checkbox", () => {
	assert.equal(
		listPaymentRefundsRequest(DEFAULT_REFUND_FILTERS, "").anomalyOnly,
		true,
	);
	const off = listPaymentRefundsRequest(
		{ ...DEFAULT_REFUND_FILTERS, anomalyOnly: false },
		"",
	);
	assert.equal(off.anomalyOnly, false);
	assert.equal(off.status, undefined);
});

test("page token is passed through and bound to the page", () => {
	let tokens = firstPage();
	assert.equal(
		listPaymentMovementsRequest(
			{
				status: PaymentMovementStatus.FAILED,
				kind: PaymentMovementKind.UNSPECIFIED,
				orderNo: "",
			},
			currentToken(tokens),
		).pageToken,
		"",
	);
	tokens = nextPage(tokens, "tok2");
	const req = listPaymentMovementsRequest(
		{
			status: PaymentMovementStatus.FAILED,
			kind: PaymentMovementKind.REVERSAL,
			orderNo: "",
		},
		currentToken(tokens),
	);
	assert.equal(req.pageToken, "tok2");
	assert.equal(req.status, PaymentMovementStatus.FAILED);
	assert.equal(req.kind, PaymentMovementKind.REVERSAL);
});

test("payment row shows int64 amount with separators and dashes for empty fields", () => {
	const row = paymentRow(
		create(PaymentSchema, {
			id: "p1",
			orders: [
				create(PaymentOrderSchema, { orderNo: "O1", storeId: "7" }),
				create(PaymentOrderSchema, { orderNo: "", storeId: "9" }),
			],
			amount: BigInt(1234567),
			status: PaymentStatus.ANOMALY,
			failureReason: "mismatch",
			createTime: timestampFromDate(new Date("2026-01-01T00:00:00Z")),
		}),
	);
	assert.equal(row.amount, "NT$ 1,234,567");
	assert.deepEqual(row.orders, [
		{ orderNo: "O1", storeId: "7" },
		{ orderNo: "—", storeId: "9" },
	]);
	assert.equal(row.statusVariant, "danger");
	assert.equal(row.failureReason, "mismatch");
	assert.equal(row.createTime, "2026/01/01 08:00:00");
});

test("refund row maps statuses and the auto flag; no create time shows a dash", () => {
	const row = refundRow(
		create(PaymentRefundSchema, {
			id: "r1",
			amount: BigInt(100),
			auto: true,
			status: PaymentRefundStatus.SUCCEEDED,
		}),
	);
	assert.equal(row.auto, "自動");
	assert.equal(row.statusVariant, "success");
	assert.equal(row.createTime, "—");
});

test("movement list defaults to ANOMALY of any kind; unspecified filters send nothing", () => {
	assert.equal(DEFAULT_MOVEMENT_FILTERS.status, PaymentMovementStatus.ANOMALY);
	const req = listPaymentMovementsRequest(DEFAULT_MOVEMENT_FILTERS, "");
	assert.equal(req.status, PaymentMovementStatus.ANOMALY);
	assert.equal(req.kind, undefined);
	const all = listPaymentMovementsRequest(
		{ ...DEFAULT_MOVEMENT_FILTERS, status: PaymentMovementStatus.UNSPECIFIED },
		"",
	);
	assert.equal(all.status, undefined);
});

test("movement row shows the kind, only anomalies are resolvable, and a reversal is not a transfer", () => {
	const reversal = movementRow(
		create(PaymentMovementSchema, {
			id: "m1",
			kind: PaymentMovementKind.REVERSAL,
			amount: BigInt(200),
			status: PaymentMovementStatus.ANOMALY,
			providerErrorCode: "code_1",
		}),
	);
	const transfer = movementRow(
		create(PaymentMovementSchema, {
			id: "m2",
			kind: PaymentMovementKind.TRANSFER,
			amount: BigInt(500),
			status: PaymentMovementStatus.CALLING,
		}),
	);
	assert.notEqual(reversal.kind, transfer.kind);
	assert.equal(reversal.amount, "NT$ 200");
	assert.equal(reversal.statusVariant, "danger");
	assert.deepEqual(reversal.resolveTargets, [{ slot: "movement", id: "m1" }]);
	assert.equal(transfer.statusVariant, "warning");
	assert.deepEqual(transfer.resolveTargets, []);
	assert.equal(reversal.providerErrorCode, "code_1");
});

test("blocked list defaults to every reason, drops unspecified, and has no account_inactive option", () => {
	const req = listBlockedSettlementsRequest(DEFAULT_BLOCKED_FILTERS, "tok");
	assert.equal(req.reason, undefined);
	assert.equal(req.pageToken, "tok");
	assert.equal(
		listBlockedSettlementsRequest(
			{ reason: SettlementBlockedReason.PROVIDER_REFUSED, orderNo: "O1" },
			"",
		).reason,
		SettlementBlockedReason.PROVIDER_REFUSED,
	);
	assert.equal(
		BLOCKED_REASON_OPTIONS.includes(SettlementBlockedReason.ACCOUNT_INACTIVE),
		false,
	);
	assert.equal(
		BLOCKED_REASON_OPTIONS.includes(SettlementBlockedReason.UNSPECIFIED),
		false,
	);
	assert.equal(
		BLOCKED_REASON_OPTIONS.includes(SettlementBlockedReason.RECONCILE_ERROR),
		true,
	);
	assert.equal(
		blockedReasonText(SettlementBlockedReason.RECONCILE_ERROR),
		"系統處理失敗",
	);
});

test("outstanding text separates owed from to-be-recovered and shows unknown when absent", () => {
	assert.equal(outstandingText(undefined), "尚未確定");
	assert.equal(outstandingText(BigInt(120)), "待補 NT$ 120");
	assert.equal(outstandingText(BigInt(-30)), "待收回 NT$ 30");
	assert.equal(outstandingText(BigInt(0)), "NT$ 0");
});

test("blocked row carries the last refused movement and a dash when there is none", () => {
	const refused = blockedRow(
		create(BlockedSettlementSchema, {
			paymentOrderId: "po1",
			orderNo: "O1",
			storeId: "7",
			reason: SettlementBlockedReason.PROVIDER_REFUSED,
			outstandingAmount: BigInt(100),
			lastRefusedMovement: create(PaymentMovementSchema, {
				kind: PaymentMovementKind.TRANSFER,
				amount: BigInt(100),
				providerErrorCode: "account_closed",
			}),
		}),
	);
	assert.equal(refused.outstanding, "待補 NT$ 100");
	assert.match(refused.lastRefused, /NT\$ 100/);
	assert.match(refused.lastRefused, /account_closed/);
	const waiting = blockedRow(
		create(BlockedSettlementSchema, {
			paymentOrderId: "po2",
			reason: SettlementBlockedReason.FACTS_PENDING,
		}),
	);
	assert.equal(waiting.outstanding, "尚未確定");
	assert.equal(waiting.lastRefused, "—");
	assert.equal(waiting.orderNo, "—");
});
