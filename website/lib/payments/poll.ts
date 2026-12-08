import type { Payment } from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { isSettled, paymentView, type SettledView } from "./state";

export const POLL_INTERVAL_MS = 2000;
export const POLL_MAX_ATTEMPTS = 15;

export type PollResult =
	| { kind: "settled"; view: SettledView }
	| { kind: "timeout" };

export interface PollOptions {
	read: () => Promise<Payment | undefined>;
	intervalMs?: number;
	maxAttempts?: number;
	signal?: AbortSignal;
}

function sleep(ms: number, signal?: AbortSignal): Promise<void> {
	return new Promise((resolve) => {
		const timer = setTimeout(done, ms);
		function done() {
			clearTimeout(timer);
			signal?.removeEventListener("abort", done);
			resolve();
		}
		signal?.addEventListener("abort", done);
	});
}

export async function pollPayment(options: PollOptions): Promise<PollResult> {
	const {
		read,
		intervalMs = POLL_INTERVAL_MS,
		maxAttempts = POLL_MAX_ATTEMPTS,
		signal,
	} = options;
	for (let attempt = 0; attempt < maxAttempts; attempt++) {
		if (signal?.aborted) return { kind: "timeout" };
		const view = paymentView(await read());
		if (isSettled(view)) return { kind: "settled", view };
		if (attempt < maxAttempts - 1) await sleep(intervalMs, signal);
	}
	return { kind: "timeout" };
}
