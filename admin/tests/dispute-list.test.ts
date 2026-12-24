import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import {
	PaymentAdminService,
	PaymentDisputeAction,
	PaymentDisputeSchema,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { PaymentDisputeStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	bodyText,
	byId,
	click,
	clickElement,
	dom,
	mount,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";

const h = React.createElement;
const logic = requireFromTest(
	"../src/app/admin/anomalies/dispute-list",
) as typeof import("../src/app/admin/anomalies/dispute-list");
const actionModule = requireFromTest(
	"../src/app/admin/anomalies/DisputeAction",
) as typeof import("../src/app/admin/anomalies/DisputeAction");
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

const twd = (units: number) => ({
	currencyCode: "TWD",
	units: BigInt(units),
});

function dispute(patch: Record<string, unknown> = {}) {
	return create(PaymentDisputeSchema, {
		id: "d1",
		externalDisputeId: "dp_1",
		status: PaymentDisputeStatus.LOST,
		amount: twd(50),
		orders: [
			{ paymentOrderId: "p1", orderNo: "PO-A", deduction: twd(30) },
			{ paymentOrderId: "p2", orderNo: "PO-B" },
		],
		...patch,
	});
}

test("a dispute row says who is charged", () => {
	assert.deepEqual(logic.disputeRow(dispute()).chargedTo, ["PO-A NT$ 30"]);
	assert.deepEqual(
		logic.disputeRow(dispute({ needsAssignment: true })).chargedTo,
		["待指定"],
	);
	assert.deepEqual(
		logic.disputeRow(dispute({ platformAbsorbed: true })).chargedTo,
		["平台承擔"],
	);
	assert.deepEqual(
		logic.disputeRow(
			dispute({ orders: [{ paymentOrderId: "p1", orderNo: "PO-A" }] }),
		).chargedTo,
		["—"],
	);
});

test("a dispute closed without a ruling reads 已結束 and charges nobody", () => {
	const row = logic.disputeRow(
		dispute({
			status: PaymentDisputeStatus.CLOSED,
			platformAbsorbed: true,
			orders: [{ paymentOrderId: "p1", orderNo: "PO-A" }],
		}),
	);
	assert.equal(row.status, "已結束");
	assert.deepEqual(row.chargedTo, ["—"]);
});

test("the status words follow the ruling", () => {
	for (const [status, word] of [
		[PaymentDisputeStatus.OPEN, "處理中"],
		[PaymentDisputeStatus.WON, "賣家勝訴"],
		[PaymentDisputeStatus.LOST, "買家勝訴"],
	] as const) {
		assert.equal(logic.disputeRow(dispute({ status })).status, word);
	}
});

test("only the server's actions are offered and the current order is not offered again", () => {
	const row = logic.disputeRow(
		dispute({
			availableActions: [PaymentDisputeAction.ASSIGN],
			orders: [
				{ paymentOrderId: "p1", orderNo: "PO-A", allocated: true },
				{ paymentOrderId: "p2", orderNo: "PO-B" },
			],
		}),
	);
	assert.deepEqual(
		row.actions.map((a) => a.title),
		["指定訂單"],
	);
	assert.deepEqual(
		row.target.choices.map((c) => c.orderNo),
		["PO-B"],
	);
});

test("an unreadable debit says the money is held instead of an amount", () => {
	assert.equal(
		logic.disputeRow(dispute({ debitBlocked: true })).debited,
		"扣款金額讀不出來，款項暫停",
	);
	assert.equal(logic.disputeRow(dispute()).debited, "—");
});

test("the list request carries every filter", () => {
	assert.deepEqual(
		logic.listPaymentDisputesRequest(
			{ orderNo: "PO-A", needsAssignmentOnly: true, disputeId: "d1" },
			"t",
		),
		{
			orderNo: "PO-A",
			needsAssignmentOnly: true,
			disputeId: "d1",
			pageSize: 20,
			pageToken: "t",
		},
	);
});

function setup(action: PaymentDisputeAction) {
	const calls: unknown[] = [];
	const transport = createRouterTransport(({ service }) => {
		service(PaymentAdminService, {
			assignPaymentDispute: (req) => {
				calls.push({
					method: "assign",
					disputeId: req.disputeId,
					paymentOrderId: req.paymentOrderId,
					reason: req.reason,
				});
				return {};
			},
			setPaymentDisputeAbsorbed: (req) => {
				calls.push({
					method: "absorb",
					disputeId: req.disputeId,
					platformAbsorbed: req.platformAbsorbed,
					reason: req.reason,
				});
				return {};
			},
		});
	});
	const view = mount(
		h(
			ToastProvider as never,
			null,
			h(actionModule.default, {
				action,
				title: "開啟",
				target: {
					disputeId: "d1",
					externalDisputeId: "dp_1",
					choices: [{ paymentOrderId: "p2", orderNo: "PO-B" }],
				},
			}),
		),
		transport,
	);
	return { calls, view };
}

test("assigning needs an order and a reason", async () => {
	const { calls, view } = setup(PaymentDisputeAction.ASSIGN);
	await view.render({ settle: false });
	await click("開啟");
	await click("確認處理");
	await until(() => bodyText().includes("請選擇訂單"), "訂單提示");
	await clickElement(
		dom.window.document.querySelector('input[name="dispute-order"]') as never,
	);
	await click("確認處理");
	await until(() => bodyText().includes("請填寫理由"), "理由提示");
	await React.act(async () => {
		setValue(byId("dispute-reason"), "  買家指 B 店  ");
	});
	await click("確認處理");
	await until(() => calls.length === 1, "已送出");
	assert.deepEqual(calls, [
		{
			method: "assign",
			disputeId: "d1",
			paymentOrderId: "p2",
			reason: "買家指 B 店",
		},
	]);
});

for (const [name, action, absorbed] of [
	["absorbing", PaymentDisputeAction.ABSORB, true],
	["charging the seller again", PaymentDisputeAction.CHARGE_SELLER, false],
] as const) {
	test(`${name} sends the choice and the reason`, async () => {
		const { calls, view } = setup(action);
		await view.render({ settle: false });
		await click("開啟");
		await React.act(async () => {
			setValue(byId("dispute-reason"), "理由一");
		});
		await click("確認處理");
		await until(() => calls.length === 1, "已送出");
		assert.deepEqual(calls, [
			{
				method: "absorb",
				disputeId: "d1",
				platformAbsorbed: absorbed,
				reason: "理由一",
			},
		]);
	});
}
