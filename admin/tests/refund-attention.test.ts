import assert from "node:assert/strict";
import test from "node:test";
import { createRouterTransport } from "@connectrpc/connect";
import {
	PaymentAdminService,
	PaymentRefundAction,
} from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import { PaymentRefundStatus } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	buttonByText,
	clickElement,
	dom,
	mount,
	navigation,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";

const h = React.createElement;
const page = requireFromTest(
	"../src/app/admin/anomalies/page",
) as typeof import("../src/app/admin/anomalies/page");
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

type Sent = { status?: number; anomalyOnly: boolean; orderNo: string };

const statusSelect = () =>
	dom.window.document.querySelector(
		'select[aria-label="退款狀態"]',
	) as HTMLSelectElement;

const anomalyOnly = () =>
	[...dom.window.document.querySelectorAll("label")]
		.find((label) => label.textContent === "只看異常")
		?.querySelector("input") as HTMLInputElement;

test("從訂單頁連結進來看得到待處理的退款；選指定狀態取消只看異常，勾回去清掉狀態", async () => {
	navigation.search = "tab=refunds&order_no=O1";
	const sent: Sent[] = [];
	const transport = createRouterTransport(({ service }) => {
		service(PaymentAdminService, {
			listPaymentRefunds: (req) => {
				sent.push({
					status: req.status,
					anomalyOnly: req.anomalyOnly,
					orderNo: req.orderNo,
				});
				return {
					refunds: [
						{
							id: "r1",
							orderNo: "O1",
							amount: { currencyCode: "TWD", units: BigInt(60) },
							status: PaymentRefundStatus.NEEDS_ACTION,
							availableActions: [PaymentRefundAction.RETRY],
						},
					],
				};
			},
		});
	});
	const view = mount(
		h(ToastProvider, null, h(page.default as never)),
		transport,
	);
	await view.render({ settle: false });
	await until(() => buttonByText("處理退款") !== undefined, "待處理的列");
	assert.deepEqual(sent[0], {
		status: undefined,
		anomalyOnly: true,
		orderNo: "O1",
	});

	await React.act(async () => {
		setValue(statusSelect(), String(PaymentRefundStatus.NEEDS_ACTION));
	});
	await until(() => sent.length === 2, "選了狀態後重查");
	assert.deepEqual(sent[1], {
		status: PaymentRefundStatus.NEEDS_ACTION,
		anomalyOnly: false,
		orderNo: "O1",
	});
	assert.equal(anomalyOnly().checked, false);

	await clickElement(anomalyOnly());
	await until(
		() => statusSelect().value === String(PaymentRefundStatus.UNSPECIFIED),
		"勾回只看異常後狀態清掉",
	);
	assert.equal(anomalyOnly().checked, true);
});
