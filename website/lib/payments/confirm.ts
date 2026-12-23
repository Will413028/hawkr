import type { Payment } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import type { Stripe, StripeElements } from "@stripe/stripe-js";
import type { AppLocale } from "@/lib/intl/locales";
import { localizeHref } from "@/lib/intl/navigation";
import { type PollResult, pollPayment } from "./poll";

export function paymentReturnUrl(
	origin: string,
	locale: AppLocale,
	orderNo: string,
): string {
	return `${origin}${localizeHref(`/payment/return?order=${encodeURIComponent(orderNo)}`, locale)}`;
}

export type ConfirmOutcome =
	| { kind: "declined"; message: string | undefined }
	| PollResult;

export async function confirmAndSettle(options: {
	stripe: Pick<Stripe, "confirmPayment">;
	elements: StripeElements;
	clientSecret?: string;
	returnUrl: string;
	read: () => Promise<Payment | undefined>;
	intervalMs?: number;
	maxAttempts?: number;
	signal?: AbortSignal;
}): Promise<ConfirmOutcome> {
	const { stripe, elements, clientSecret, returnUrl, read, ...poll } = options;
	const params = { return_url: returnUrl };
	const result = await (clientSecret
		? stripe.confirmPayment({
				elements,
				clientSecret,
				confirmParams: params,
				redirect: "if_required",
			})
		: stripe.confirmPayment({
				elements,
				confirmParams: params,
				redirect: "if_required",
			}));
	if (result.error) return { kind: "declined", message: result.error.message };
	return pollPayment({ read, ...poll });
}
