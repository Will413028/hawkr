import type { Payment } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { paymentAppClient } from "@/lib/connect/payment";
import { type PollResult, pollPayment } from "./poll";
import { isSettled, paymentView } from "./state";

export async function createPayment(
	orderNos: string | string[],
): Promise<Payment | undefined> {
	const list = Array.isArray(orderNos) ? orderNos : [orderNos];
	const res = await paymentAppClient().createPayment({ orderNos: list });
	return res.payment;
}

export async function getPayment(
	orderNo: string,
): Promise<Payment | undefined> {
	const res = await paymentAppClient().getPayment({ orderNo });
	return res.payment;
}

export async function openPayment(
	orderNo: string,
	signal?: AbortSignal,
): Promise<PollResult> {
	const payment = await createPayment(orderNo);
	const view = paymentView(payment);
	if (isSettled(view)) return { kind: "settled", view };
	return pollPayment({ read: () => getPayment(orderNo), signal });
}
