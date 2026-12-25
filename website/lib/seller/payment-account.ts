import { Code, ConnectError } from "@connectrpc/connect";
import {
	EmbeddedOnboardingRuntime,
	PaymentAccountStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	type ClosedStorePayout,
	type CreatePaymentOnboardingSessionResponse,
	type GetMyOnboardingResponse,
	OnboardingReturnDestination,
	type PaymentAccount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	paymentPaymentAccountStatus,
	sellerPaymentAccountPayoutsInactiveNote,
} from "@hawkr/ui-text/keys";
import { sellerAppClient } from "../connect/seller";
import { optionalText, type UiText } from "../i18n/ui-text";
import {
	paymentAccountCompleted,
	paymentAccountTask,
} from "./onboarding-summary";
import type { StatusBannerTone } from "./status-tone";

type SellerClient = ReturnType<typeof sellerAppClient>;

export async function fetchMyPaymentAccount(
	storeId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<PaymentAccount | null> {
	try {
		const res = await client().getMyPaymentAccount({ storeId });
		return res.account ?? null;
	} catch (e) {
		if (ConnectError.from(e).code === Code.NotFound) return null;
		throw e;
	}
}

export type OnboardingSession =
	| { kind: "hosted"; url: string }
	| {
			kind: "embedded";
			provider: "stripe";
			clientSecret: string;
			publishableKey: string;
	  };

export async function fetchMyClosedStorePayouts(
	client: () => SellerClient = sellerAppClient,
): Promise<ClosedStorePayout[]> {
	const res = await client().getMyClosedStorePayouts({});
	return res.stores;
}

export async function refreshClosedStorePaymentAccount(
	storeId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<void> {
	await client().refreshClosedStorePaymentAccount({ storeId });
}

export async function createPaymentOnboardingSession(
	storeId: string,
	client: () => SellerClient = sellerAppClient,
	destination: OnboardingReturnDestination = OnboardingReturnDestination.WEBSITE_CERTIFICATION,
): Promise<OnboardingSession> {
	const res = await client().createPaymentOnboardingSession({
		storeId,
		destination,
		embeddedRuntimes: [EmbeddedOnboardingRuntime.STRIPE_CONNECT_JS],
	});
	return onboardingSessionOf(res.session);
}

export async function createClosedStorePaymentOnboardingSession(
	storeId: string,
	client: () => SellerClient = sellerAppClient,
): Promise<OnboardingSession> {
	const res = await client().createClosedStorePaymentOnboardingSession({
		storeId,
		embeddedRuntimes: [EmbeddedOnboardingRuntime.STRIPE_CONNECT_JS],
	});
	return onboardingSessionOf(res.session);
}

function onboardingSessionOf(
	session: CreatePaymentOnboardingSessionResponse["session"],
): OnboardingSession {
	switch (session.case) {
		case "hosted":
			if (!session.value.url) throw new Error("onboarding link is empty");
			return { kind: "hosted", url: session.value.url };
		case "embedded": {
			const provider = session.value.provider;
			if (provider.case !== "stripe")
				throw new Error("unknown payment provider");
			if (!provider.value.clientSecret) {
				throw new Error("onboarding client secret is empty");
			}
			if (!provider.value.publishableKey) {
				throw new Error("onboarding publishable key is empty");
			}
			return {
				kind: "embedded",
				provider: "stripe",
				clientSecret: provider.value.clientSecret,
				publishableKey: provider.value.publishableKey,
			};
		}
		default:
			throw new Error("unknown onboarding session");
	}
}

export function paymentAccountTone(
	status: PaymentAccountStatus,
): StatusBannerTone | undefined {
	switch (status) {
		case PaymentAccountStatus.NOT_CREATED:
		case PaymentAccountStatus.UNDER_REVIEW:
			return "info";
		case PaymentAccountStatus.ACTION_REQUIRED:
			return "warning";
		case PaymentAccountStatus.ENABLED:
			return "success";
		case PaymentAccountStatus.DISABLED:
			return "danger";
		default:
			return undefined;
	}
}

export interface PaymentAccountCopy {
	badge: string | undefined;

	payoutsNote: string | undefined;
}

export function paymentAccountCopy(
	ut: UiText,
	account: PaymentAccount,
): PaymentAccountCopy {
	return {
		badge: optionalText(ut, paymentPaymentAccountStatus(account.status)),
		payoutsNote:
			account.status === PaymentAccountStatus.ENABLED && !account.payoutsActive
				? ut(sellerPaymentAccountPayoutsInactiveNote())
				: undefined,
	};
}

export function paymentBannerCopy(
	ut: UiText,
	account: PaymentAccount | null | undefined,
	onboarding: GetMyOnboardingResponse | null | undefined,
): (PaymentAccountCopy & { description: string }) | null {
	if (!account || !onboarding || paymentAccountCompleted(onboarding)) {
		return null;
	}
	return {
		...paymentAccountCopy(ut, account),
		description: paymentAccountTask(onboarding)?.status?.message ?? "",
	};
}

export const CONTACT_HREF = "/contact";
