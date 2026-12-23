"use client";

import { loadStripe } from "@stripe/stripe-js";
import * as React from "react";

export function useStripeLoader(publishableKey: string | null) {
	const [attempt, setAttempt] = React.useState(0);
	const [failedLoad, setFailedLoad] = React.useState("");
	const load = `${attempt}:${publishableKey}`;
	const stripe = React.useMemo(
		() =>
			publishableKey
				? loadStripe(publishableKey).catch(() => {
						setFailedLoad(load);
						return null;
					})
				: null,
		[publishableKey, load],
	);
	const retry = React.useCallback(() => setAttempt((n) => n + 1), []);
	return { stripe, failed: failedLoad === load, retry };
}
