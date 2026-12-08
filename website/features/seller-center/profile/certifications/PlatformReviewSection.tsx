"use client";

import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import {
	type KYCApplication,
	KYCStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	commonUnknown,
	sellerKYCApplicationDecideTime,
	sellerKYCApplicationSubmitTime,
	sellerKYCStatus,
} from "@hawkr/ui-text/keys";
import Button from "@/components/ui/Button";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { optionalText, useUiText } from "@/lib/i18n/ui-text";
import { kycCancellable, kycStatusTone } from "@/lib/seller/kyc";

type Stamp = { kind: "decide" | "submit"; at: Timestamp };

function timeOf(
	application: KYCApplication | null,
	status: KYCStatus | undefined,
): Stamp | undefined {
	if (status === KYCStatus.KYC_STATUS_APPROVED && application?.decideTime) {
		return { kind: "decide", at: application.decideTime };
	}
	if (status === KYCStatus.KYC_STATUS_SUBMITTED && application?.submitTime) {
		return { kind: "submit", at: application.submitTime };
	}
	return undefined;
}

export function PlatformReviewSection({
	application,
	status,
	submitted,
	cancelling,
	onCancel,
}: {
	application: KYCApplication | null;

	status: KYCStatus | undefined;

	submitted: boolean;
	cancelling: boolean;
	onCancel: () => void;
}) {
	const ut = useUiText();
	const known = status !== undefined;
	const badge = known
		? (optionalText(ut, sellerKYCStatus(status)) ?? ut(commonUnknown()))
		: "未送出";
	const tone = known ? (kycStatusTone(status) ?? "neutral") : "neutral";
	const inReview = kycCancellable(status);
	const stamp = timeOf(application, status);
	return (
		<section className="seller-card" aria-label="平台審核">
			<header className="seller-card__head">
				<h2>平台審核</h2>
			</header>
			<div className={`seller-cert__status is-${tone}`}>
				<strong>{badge}</strong>
				{stamp?.kind === "decide" && (
					<p>
						{ut(
							sellerKYCApplicationDecideTime({
								time: formatTaipeiDateTime(timestampDate(stamp.at)),
							}),
						)}
					</p>
				)}
				{stamp?.kind === "submit" && (
					<p>
						{ut(
							sellerKYCApplicationSubmitTime({
								time: formatTaipeiDateTime(timestampDate(stamp.at)),
							}),
						)}
					</p>
				)}
				{submitted ? <p>審核完成後會以通知告知你結果。</p> : null}
			</div>
			{inReview && (
				<Button
					variant="bordered"
					size="sm"
					onClick={onCancel}
					isLoading={cancelling}
					disabled={cancelling}
					loadingLabel="取消申請中…"
				>
					取消申請
				</Button>
			)}
		</section>
	);
}
