import { CodedError } from "@/lib/errors/coded";
import type { OnboardingSession } from "./payment-account";

export const PAYMENT_PARAM = "payment";
export type PaymentParam = "return" | "refresh";

export function paymentParamOf(value: string | null): PaymentParam | null {
	return value === "return" || value === "refresh" ? value : null;
}

export type OnboardingStart =
	| { kind: "redirect"; url: string }
	| {
			kind: "embedded";
			provider: "stripe";
			publishableKey: string;
			fetchClientSecret: () => Promise<string>;
	  };

interface StartDeps {
	createSession: () => Promise<OnboardingSession>;
}

export async function startOnboarding(
	deps: StartDeps,
): Promise<OnboardingStart> {
	const session = await deps.createSession();
	switch (session.kind) {
		case "hosted":
			return { kind: "redirect", url: session.url };
		case "embedded": {
			let first: string | null = session.clientSecret;
			return {
				kind: "embedded",
				provider: session.provider,
				publishableKey: session.publishableKey,
				fetchClientSecret: () => {
					if (first !== null) {
						const secret = first;
						first = null;
						return Promise.resolve(secret);
					}
					return embeddedClientSecret(deps.createSession);
				},
			};
		}
		default:
			throw new Error("unknown onboarding session");
	}
}

export async function embeddedClientSecret(
	createSession: () => Promise<OnboardingSession>,
): Promise<string> {
	const session = await createSession();
	if (session.kind !== "embedded") {
		throw new CodedError("seller.onboardingNotEmbedded");
	}
	return session.clientSecret;
}

interface ConfirmDeps {
	refreshAccount: () => Promise<void>;

	readAccount: () => Promise<unknown>;
}

export async function confirmPaymentReturn(deps: ConfirmDeps): Promise<void> {
	try {
		await deps.refreshAccount();
	} catch {}
	await deps.readAccount();
}
