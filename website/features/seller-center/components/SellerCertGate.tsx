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
	application?: KYCApplication | null;

	platformReviewCompleted?: boolean;

	paymentAccount?: PaymentAccount | null;

	onboarding?: GetMyOnboardingResponse | null;

	subject?: string;

	title?: string;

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
