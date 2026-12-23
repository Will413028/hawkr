"use client";

import type { MoneyValue } from "@hawkr/api/proto/money";
import {
	Elements,
	PaymentElement,
	useElements,
	useStripe,
} from "@stripe/react-stripe-js";
import { loadStripe } from "@stripe/stripe-js";
import { useTranslations } from "next-intl";
import * as React from "react";
import type { StripeHandle } from "@/lib/checkout/pay";
import { activeLocale } from "@/lib/intl/active-locale";
import { minorNumber } from "@/lib/money/minor-units";
import { PAYMENT_ELEMENT_APPEARANCE } from "@/lib/payments/appearance";
import { stripeAmount } from "@/lib/payments/stripe-amount";

export default function PaymentSection({
	amount,
	publishableKey,
	onHandle,
}: {
	amount: MoneyValue | undefined;
	publishableKey: string;
	onHandle: (handle: StripeHandle | null) => void;
}) {
	const t = useTranslations("checkout");
	const free = amount !== undefined && minorNumber(amount) === 0;
	const stripePromise = React.useMemo(
		() => (publishableKey ? loadStripe(publishableKey) : null),
		[publishableKey],
	);
	if (!amount) {
		return (
			<p className="m-0 text-xs text-foreground-soft">{t("calculating")}</p>
		);
	}
	if (free) {
		return (
			<div className="flex items-center gap-3 p-[14px_16px] bg-content2 border border-divider rounded-hkui-lg">
				<span className="text-success-600 text-lg shrink-0" aria-hidden="true">
					✓
				</span>
				<div className="flex flex-col gap-[2px]">
					<strong className="text-sm font-bold text-foreground">
						{t("noPaymentTitle")}
					</strong>
					<span className="text-xs text-foreground-soft font-normal">
						{t("noPaymentBody")}
					</span>
				</div>
			</div>
		);
	}
	if (!stripePromise) {
		return (
			<p role="alert" className="m-0 text-sm text-danger-600">
				{t("paymentUnavailable")}
			</p>
		);
	}
	return (
		<Elements
			stripe={stripePromise}
			options={{
				mode: "payment",
				amount: stripeAmount(amount),
				currency: amount.currencyCode.toLowerCase(),
				appearance: PAYMENT_ELEMENT_APPEARANCE,
				locale: activeLocale() === "en" ? "en" : "zh-TW",
			}}
		>
			<Fields onHandle={onHandle} />
		</Elements>
	);
}

function Fields({
	onHandle,
}: {
	onHandle: (handle: StripeHandle | null) => void;
}) {
	const stripe = useStripe();
	const elements = useElements();
	React.useEffect(() => {
		onHandle(stripe && elements ? { stripe, elements } : null);
		return () => onHandle(null);
	}, [stripe, elements, onHandle]);
	return <PaymentElement />;
}
