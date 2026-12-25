import type {
	GetMyOnboardingResponse,
	KYCApplication,
	PaymentAccount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { optionalErrorText } from "@/lib/connect/error-text";
import {
	useMyKyc,
	useMyOnboarding,
	useMyPaymentAccount,
	useSellerSelf,
} from "@/lib/hooks/useSellerSelf";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import {
	paymentAccountCompleted,
	platformReviewCompleted,
} from "./onboarding-summary";
import { isStoreCertified, type MyStore } from "./store";

export interface CertGate {
	loading: boolean;

	approved: boolean;

	platformReviewCompleted: boolean;

	paymentAccountCompleted: boolean;

	onboarding: GetMyOnboardingResponse | null;

	application: KYCApplication | null;

	paymentAccount: PaymentAccount | null;

	seller: MyStore | null;
	error: string | null;
	refresh: () => void;
}

export function useCertGate(): CertGate {
	const defaults = useDefaultErrorText();
	const { data: seller, loading, error, refresh } = useSellerSelf();
	const { application, loading: kycLoading } = useMyKyc();
	const { onboarding, loading: onboardingLoading } = useMyOnboarding();
	const { account: paymentAccount, loading: paymentLoading } =
		useMyPaymentAccount({ enabled: platformReviewCompleted(onboarding) });
	const reload = () => {
		void refresh();
	};

	if (loading || kycLoading || onboardingLoading || paymentLoading) {
		return {
			loading: true,
			approved: false,
			platformReviewCompleted: false,
			paymentAccountCompleted: false,
			onboarding: null,
			application: null,
			paymentAccount: null,
			seller: null,
			error: null,
			refresh: reload,
		};
	}

	if (!seller) {
		return {
			loading: false,
			approved: false,
			platformReviewCompleted: false,
			paymentAccountCompleted: false,
			onboarding: null,
			application: null,
			paymentAccount: null,
			seller: null,
			error: optionalErrorText(error, defaults),
			refresh: reload,
		};
	}

	const approved = isStoreCertified(seller);
	return {
		loading: false,
		approved,
		platformReviewCompleted: platformReviewCompleted(onboarding),
		paymentAccountCompleted: paymentAccountCompleted(onboarding),
		onboarding,
		application,
		paymentAccount,
		seller,
		error: null,
		refresh: reload,
	};
}

export const CERT_PAGE_HREF = "/seller-center/me/certifications";
