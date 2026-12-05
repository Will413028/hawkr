"use client";

import type {
	GetMyOnboardingResponse,
	KYCApplication,
	PaymentAccount,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { sellerKYCStatus } from "@hawkr/ui-text/keys";
import AppIcon from "@/components/shared/AppIcon";
import Button from "@/components/ui/Button";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import { CERT_PAGE_HREF } from "@/lib/seller/cert-gate";
import { paymentAccountTask } from "@/lib/seller/onboarding-summary";
import { paymentAccountCopy } from "@/lib/seller/payment-account";

interface Props {
	/** 申請（`useCertGate().application`）；沒有申請是 null。 */
	application?: KYCApplication | null;
	/** 平台審核已完成（`useCertGate().platformReviewCompleted`，開通摘要的答案）；省略視為還沒完成。 */
	platformReviewCompleted?: boolean;
	/** 收款帳戶（`useCertGate().paymentAccount`）；平台審核核准之前沒有。 */
	paymentAccount?: PaymentAccount | null;
	/** 開通摘要（`useCertGate().onboarding`）；收款帳戶的說明句讀它的收款帳戶任務。 */
	onboarding?: GetMyOnboardingResponse | null;
	/** Subject the seller is being blocked from doing — used to template
	 * the default message ("通過後就能{subject}"). Default: "繼續". */
	subject?: string;
	/** Optional override when a page needs a more specific heading. */
	title?: string;
	/** Optional extra class for page-specific spacing hooks. */
	className?: string;
	detail?: string;
}

export function SellerCertGate({
	application,
	platformReviewCompleted = false,
	paymentAccount,
	onboarding,
	subject = "繼續",
	title,
	className,
	detail,
}: Props) {
	const ut = useUiText();
	const payment =
		platformReviewCompleted && paymentAccount
			? paymentAccountCopy(ut, paymentAccount)
			: null;
	const reviewStatus = application
		? optionalText(ut, sellerKYCStatus(application.status))
		: undefined;
	const taskSentence = paymentAccountTask(onboarding)?.status?.message;
	const message =
		payment && taskSentence
			? taskSentence
			: `通過平台審核並啟用收款帳戶後，就能${subject}。`;
	const status = payment?.badge ?? reviewStatus ?? "未送出";

	return (
		<div
			className={["seller-cert-gate", className].filter(Boolean).join(" ")}
			role="status"
		>
			<div className="seller-cert-gate__icon" aria-hidden="true">
				<AppIcon name="shield" size={40} />
			</div>
			<div className="seller-cert-gate__body">
				<span className="seller-cert-gate__eyebrow">商家認證</span>
				<strong>{title ?? "尚未通過商家認證"}</strong>
				<p>{message}</p>
				<p className="seller-cert-gate__detail">目前狀態：{status}</p>
				{detail ? <p className="seller-cert-gate__detail">{detail}</p> : null}
			</div>
			<Button href={CERT_PAGE_HREF} className="seller-cert-gate__action">
				前往商家認證
			</Button>
		</div>
	);
}
