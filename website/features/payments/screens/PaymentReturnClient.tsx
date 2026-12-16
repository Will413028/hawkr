"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { useSearchParams } from "next/navigation";
import * as React from "react";
import PaymentStatusCard, {
	type PaymentStatusKind,
} from "@/features/payments/components/PaymentStatusCard";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { getPayment } from "@/lib/payments/api";
import { pollPayment } from "@/lib/payments/poll";
import { readPaymentOrderNo } from "@/lib/payments/query";

export default function PaymentReturnClient() {
	return (
		<React.Suspense fallback={null}>
			<Inner />
		</React.Suspense>
	);
}

type Outcome = { kind: PaymentStatusKind; message?: string };

function Inner() {
	const router = useObservedRouter("payment_return");
	const params = useSearchParams();
	const orderNo = readPaymentOrderNo(params);
	const defaultErrors = useDefaultErrorText();
	const defaultErrorsRef = React.useRef(defaultErrors);
	defaultErrorsRef.current = defaultErrors;
	const [outcome, setOutcome] = React.useState<Outcome>({ kind: "waiting" });

	React.useEffect(() => {
		if (!orderNo) {
			router.replace("/account/orders");
			return;
		}
		const abort = new AbortController();
		pollPayment({ read: () => getPayment(orderNo), signal: abort.signal })
			.then((result) => {
				if (abort.signal.aborted) return;
				if (result.kind === "timeout") return setOutcome({ kind: "timeout" });
				const { view } = result;
				if (view.kind === "succeeded") {
					router.replace(
						`/checkout/success?order=${encodeURIComponent(orderNo)}`,
					);
					return setOutcome({ kind: "succeeded" });
				}
				if (view.kind === "anomaly") return setOutcome({ kind: "anomaly" });
				router.replace(`/orders/${encodeURIComponent(orderNo)}`);
			})
			.catch((e) => {
				if (!abort.signal.aborted) {
					setOutcome({
						kind: "error",
						message: errorText(e, defaultErrorsRef.current),
					});
				}
			});
		return () => abort.abort();
	}, [orderNo, router]);

	return (
		<PaymentStatusCard
			kind={outcome.kind}
			orderNo={orderNo}
			message={outcome.message}
		/>
	);
}
