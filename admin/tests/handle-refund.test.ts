import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { OrderingAdminService } from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import {
	PaymentAdminService,
	PaymentRefundAction,
	PaymentRefundDuplicateResolution,
	PaymentRefundSchema,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { PaymentRefundStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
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
const actionModule = requireFromTest(
	"../src/app/admin/anomalies/HandleRefundAction",
) as typeof import("../src/app/admin/anomalies/HandleRefundAction");
const duplicateModule = requireFromTest(
	"../src/app/admin/anomalies/DuplicateRefundAction",
) as typeof import("../src/app/admin/anomalies/DuplicateRefundAction");
const logic = requireFromTest(
	"../src/app/admin/anomalies/handle-refund",
) as typeof import("../src/app/admin/anomalies/handle-refund");
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

const ALL = [
	PaymentRefundAction.RETRY,
	PaymentRefundAction.RECORD_EXTERNAL,
	PaymentRefundAction.RECORD_DISPUTE_RECOVERY,
	PaymentRefundAction.WAIVE,
];

function setup(
	target: Partial<
		import("../src/app/admin/anomalies/handle-refund").HandleTarget
	> = {},
) {
	const calls: Array<{ method: string; request: unknown }> = [];
	const record = (method: string) => (request: object) => {
		const { $typeName: _, ...rest } = request as { $typeName: string };
		calls.push({ method, request: rest });
		return {};
	};
	const transport = createRouterTransport(({ service }) => {
		service(PaymentAdminService, {
			retryPaymentRefund: record("retry"),
			recordExternalPaymentRefund: record("external"),
			recordPaymentRefundDisputeRecovery: record("dispute"),
			resolvePaymentRefundDuplicate: record("duplicate"),
		});
		service(OrderingAdminService, { waiveOrderRefund: record("waive") });
	});
	const view = mount(
		h(
			ToastProvider,
			null,
			h(actionModule.default, {
				target: {
					refundId: "r1",
					actions: ALL,
					retryRequiresConfirmation: false,
					hasOpenDispute: false,
					...target,
				},
			}),
		),
		transport,
	);
	return { calls, view, transport };
}

const radio = (choice: string) =>
	dom.window.document.querySelector(
		`input[name="refund-choice"][value="${choice}"]`,
	) as HTMLInputElement;

const fill = (id: string, value: string) =>
	React.act(async () => {
		setValue(byId(id), value);
	});

test("重新退款：前一次不確定時沒勾核對不送出，勾了才帶確認與備註", async () => {
	const { calls, view } = setup({ retryRequiresConfirmation: true });
	await view.render({ settle: false });
	await click("處理退款");
	assert.match(
		bodyText(),
		/買家還沒收到這筆退款。選擇處理方式，操作會留下紀錄。/,
	);
	await clickElement(radio("retry"));
	await fill("refund-note", "  重試 ");
	await click("確認處理");
	assert.match(bodyText(), /請先到金流商後台核對/);
	assert.equal(calls.length, 0);
	await clickElement(byId("refund-confirmed"));
	await click("確認處理");
	await until(() => calls.length === 1, "已送出");
	assert.deepEqual(calls, [
		{
			method: "retry",
			request: { refundId: "r1", confirmedAtProvider: true, note: "重試" },
		},
	]);
});

test("前一次結果確定時不出現核對勾選", async () => {
	const { view } = setup();
	await view.render({ settle: false });
	await click("處理退款");
	await clickElement(radio("retry"));
	assert.equal(dom.window.document.getElementById("refund-confirmed"), null);
});

test("已用其他方式退款：送出日期與參考編號", async () => {
	const { calls, view } = setup();
	await view.render({ settle: false });
	await click("處理退款");
	await clickElement(radio("external"));
	assert.match(bodyText(), /不要填買家的銀行帳號/);
	await click("確認處理");
	assert.match(bodyText(), /請填寫匯款日期/);
	await fill("refund-transferred-on", "2026-12-24");
	await fill("refund-reference", " TX-1 ");
	await click("確認處理");
	await until(() => calls.length === 1, "已送出");
	const sent = calls[0]?.request as {
		transferredOn: { year: number; month: number; day: number };
		reference: string;
	};
	assert.equal(calls[0]?.method, "external");
	assert.deepEqual(
		[sent.transferredOn.year, sent.transferredOn.month, sent.transferredOn.day],
		[2026, 12, 24],
	);
	assert.equal(sent.reference, "TX-1");
});

test("爭議取回與確定不退各走自己的 RPC", async () => {
	const dispute = setup();
	await dispute.view.render({ settle: false });
	await click("處理退款");
	await clickElement(radio("dispute"));
	await fill("refund-dispute", "dp_1");
	await click("確認處理");
	await until(() => dispute.calls.length === 1, "已送出");
	assert.deepEqual(dispute.calls[0], {
		method: "dispute",
		request: { refundId: "r1", externalDisputeId: "dp_1" },
	});
	await dispute.view.unmount();

	const waive = setup();
	await waive.view.render({ settle: false });
	await click("處理退款");
	await clickElement(radio("waive"));
	await click("確認處理");
	assert.match(bodyText(), /請填寫理由/);
	await fill("refund-reason", "退貨不成立");
	await click("確認處理");
	await until(() => waive.calls.length === 1, "已送出");
	assert.deepEqual(waive.calls[0], {
		method: "waive",
		request: { refundId: "r1", reason: "退貨不成立" },
	});
});

test("爭議中停用前兩項，取消訂單的退款停用確定不退，各帶原因", async () => {
	const { view } = setup({
		actions: [PaymentRefundAction.RECORD_DISPUTE_RECOVERY],
		hasOpenDispute: true,
	});
	await view.render({ settle: false });
	await click("處理退款");
	assert.equal(radio("retry").disabled, true);
	assert.equal(radio("external").disabled, true);
	assert.equal(radio("dispute").disabled, false);
	assert.equal(radio("waive").disabled, true);
	assert.match(bodyText(), /銀行爭議處理中，結束後才能退款/);
	assert.match(bodyText(), /取消訂單的退款不能撤銷/);
});

test("處理重複退款：要選結果、要填備註", async () => {
	const { calls, transport } = setup();
	const view = mount(
		h(
			ToastProvider,
			null,
			h(duplicateModule.default, { duplicateId: "d1", orderNo: "O1" }),
		),
		transport,
	);
	await view.render({ settle: false });
	await click("處理重複退款");
	await click("確認處理");
	assert.match(bodyText(), /請選擇處理結果/);
	await clickElement(
		dom.window.document.querySelector(
			'input[name="duplicate-resolution"][value="absorbed"]',
		) as HTMLInputElement,
	);
	await click("確認處理");
	assert.match(bodyText(), /請填寫備註/);
	await fill("duplicate-note", "平台吸收");
	await click("確認處理");
	await until(() => calls.length === 1, "已送出");
	assert.deepEqual(calls[0], {
		method: "duplicate",
		request: {
			id: "d1",
			resolution: PaymentRefundDuplicateResolution.ABSORBED,
			note: "平台吸收",
		},
	});
});

test("只有伺服器給了動作的退款才有處理目標與等待天數", () => {
	const since = { seconds: BigInt(1_797_800_000), nanos: 0 };
	const row = create(PaymentRefundSchema, {
		id: "r1",
		status: PaymentRefundStatus.NEEDS_ACTION,
		needsActionTime: since,
		availableActions: ALL,
		hasOpenDispute: true,
		retryRequiresConfirmation: true,
	});
	assert.deepEqual(logic.handleTarget(row), {
		refundId: "r1",
		actions: ALL,
		retryRequiresConfirmation: true,
		hasOpenDispute: true,
	});
	const threeDays = 1_797_800_000_000 + 3 * 86_400_000 + 1000;
	assert.equal(logic.waitingText(row, threeDays), "已等待 3 天");
	const done = create(PaymentRefundSchema, { id: "r2" });
	assert.equal(logic.handleTarget(done), null);
	assert.equal(logic.waitingText(done, threeDays), "");
});
