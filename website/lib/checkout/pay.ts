import type { Stripe, StripeElements } from "@stripe/stripe-js";
import { activeLocale } from "@/lib/intl/active-locale";
import { getPayment, startPayment } from "@/lib/payments/api";
import { confirmAndSettle, paymentReturnUrl } from "@/lib/payments/confirm";

export interface StripeHandle {
	stripe: Stripe;
	elements: StripeElements;
}

export type PayOutcome =
	| { kind: "succeeded" }
	| { kind: "payment-page" }
	| { kind: "unfinished"; message: string | undefined };

export async function payOrders(
	handle: StripeHandle,
	orderNos: string[],
): Promise<PayOutcome> {
	const { result } = await startPayment(orderNos);
	if (result.kind === "timeout") return { kind: "payment-page" };
	if (result.view.kind === "succeeded") return { kind: "succeeded" };
	if (result.view.kind === "anomaly") return { kind: "payment-page" };
	if (result.view.kind === "retry") {
		return { kind: "unfinished", message: undefined };
	}
	const outcome = await confirmAndSettle({
		...handle,
		clientSecret: result.view.clientSecret,
		returnUrl: paymentReturnUrl(
			window.location.origin,
			activeLocale(),
			orderNos[0],
		),
		read: () => getPayment(orderNos[0]),
	});
	if (outcome.kind === "declined") {
		return { kind: "unfinished", message: outcome.message };
	}
	if (outcome.kind === "timeout") return { kind: "payment-page" };
	if (outcome.view.kind === "succeeded") return { kind: "succeeded" };
	if (outcome.view.kind === "anomaly") return { kind: "payment-page" };
	return { kind: "unfinished", message: undefined };
}
