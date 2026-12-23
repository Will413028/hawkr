import { Code, ConnectError } from "@connectrpc/connect";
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

export async function findPayment(
	orderNo: string,
): Promise<Payment | undefined> {
	try {
		return await getPayment(orderNo);
	} catch (error) {
		if (ConnectError.from(error).code === Code.NotFound) return undefined;
		throw error;
	}
}

export interface OpenedPayment {
	result: PollResult;
	orderNos: string[];
	payment: Payment | undefined;
}

export async function followPayment(
	payment: Payment | undefined,
	orderNos: string[],
	signal?: AbortSignal,
): Promise<OpenedPayment> {
	const view = paymentView(payment);
	const result: PollResult = isSettled(view)
		? { kind: "settled", view }
		: await pollPayment({ read: () => getPayment(orderNos[0]), signal });
	return { result, orderNos, payment };
}

export async function startPayment(
	orderNos: string[],
	signal?: AbortSignal,
): Promise<OpenedPayment> {
	return followPayment(await createPayment(orderNos), orderNos, signal);
}

export async function openPayment(
	orderNo: string,
	signal?: AbortSignal,
): Promise<OpenedPayment> {
	const existing = await findPayment(orderNo);
	const orderNos = existing?.orderNos.length
		? [...existing.orderNos]
		: [orderNo];
	return startPayment(orderNos, signal);
}
