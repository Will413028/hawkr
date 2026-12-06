import type {
	GetMyOnboardingResponse,
	KYCApplication,
	PaymentAccount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	useMyKyc,
	useMyOnboarding,
	useMyPaymentAccount,
	useSellerSelf,
} from "@/lib/hooks/useSellerSelf";
import {
	paymentAccountCompleted,
	platformReviewCompleted,
} from "./onboarding-summary";
import { isStoreCertified, type MyStore } from "./store";

export interface CertGate {
	loading: boolean;
	/** 商家認證已核准：公開曝光的 KYC 條件已滿足。 */
	approved: boolean;
	/** 平台審核已完成（開通摘要 PLATFORM_REVIEW 是 COMPLETED）；沒讀到摘要時是 false。 */
	platformReviewCompleted: boolean;
	/** 收款帳戶任務已完成（開通摘要 PAYMENT_ACCOUNT 是 COMPLETED）；沒讀到摘要時是 false。 */
	paymentAccountCompleted: boolean;
	/** 開通摘要（GetMyOnboarding）；沒讀到時是 null。 */
	onboarding: GetMyOnboardingResponse | null;
	/** 申請（GetMyKYC）；沒有申請或沒讀到時是 null。 */
	application: KYCApplication | null;
	/** 收款帳戶（GetMyPaymentAccount，平台審核核准後才讀）；還沒有或沒讀到時是 null。 */
	paymentAccount: PaymentAccount | null;
	/** 店家（GetMyStore 的回應），沒讀到時是 null。 */
	seller: MyStore | null;
	error: string | null;
	refresh: () => void;
}

export function useCertGate(): CertGate {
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
			error: error ? error.message : null,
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
