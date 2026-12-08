import {
	type Payment,
	PaymentStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";

export type PaymentView =
	| { kind: "pay"; clientSecret: string; publishableKey: string }
	| { kind: "wait" }
	| { kind: "succeeded" }
	| { kind: "retry" }
	| { kind: "anomaly" }
	| { kind: "unknown" };

export function paymentView(payment: Payment | undefined): PaymentView {
	if (!payment) return { kind: "unknown" };
	switch (payment.status) {
		case PaymentStatus.AWAITING_PAYMENT: {
			const provider = payment.session?.provider;
			if (provider?.case === "stripe" && provider.value.clientSecret) {
				return {
					kind: "pay",
					clientSecret: provider.value.clientSecret,
					publishableKey: provider.value.publishableKey,
				};
			}
			return { kind: "wait" };
		}
		case PaymentStatus.CREATING:
		case PaymentStatus.PROCESSING:
			return { kind: "wait" };
		case PaymentStatus.SUCCEEDED:
			return { kind: "succeeded" };
		case PaymentStatus.CANCELED:
		case PaymentStatus.CREATE_FAILED:
			return { kind: "retry" };
		case PaymentStatus.ANOMALY:
			return { kind: "anomaly" };
		default:
			return { kind: "unknown" };
	}
}

export type SettledView = Exclude<PaymentView, { kind: "wait" | "unknown" }>;

export function isSettled(view: PaymentView): view is SettledView {
	return view.kind !== "wait" && view.kind !== "unknown";
}
