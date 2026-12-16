import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	type AdminCampaign,
	AdminCampaignInputSchema,
	CreateCampaignRequestSchema,
	SetSellerQuotaRequestSchema,
	VoidVoucherRequestSchema,
} from "@hawkr/api/gen/hawkr/admin/coupon/v1alpha1/coupon_pb";
import {
	CashDiscountSchema,
	PercentDiscountSchema,
	TargetType,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";

export type CouponCampaignForm = {
	title: string;
	discount:
		| { kind: "cash"; amount: string }
		| { kind: "percent"; percent: string; maxDiscount: string };
	threshold: string;
	targetType: TargetType.ALL | TargetType.DESIGNATED;
	designatedBuyerIds: string;
	startTime: string;
	endTime: string;
	issueLimit: { kind: "unlimited" } | { kind: "limited"; amount: string };
};

export function platformCampaignTargetType(
	targetType: number,
): CouponCampaignForm["targetType"] | undefined {
	switch (targetType) {
		case TargetType.ALL:
			return TargetType.ALL;
		case TargetType.DESIGNATED:
			return TargetType.DESIGNATED;
		default:
			return undefined;
	}
}

export function isDesignatedTarget(targetType: TargetType | undefined) {
	return targetType === TargetType.DESIGNATED;
}

export function buildCreateCampaignRequest(form: CouponCampaignForm) {
	const discount =
		form.discount.kind === "cash"
			? {
					case: "cash" as const,
					value: create(CashDiscountSchema, {
						amount: BigInt(form.discount.amount),
					}),
				}
			: {
					case: "percent" as const,
					value: create(PercentDiscountSchema, {
						percent: Number(form.discount.percent),
						maxAmount: BigInt(form.discount.maxDiscount),
					}),
				};
	const campaign = create(AdminCampaignInputSchema, {
		title: form.title.trim(),
		discount,
		thresholdAmount: BigInt(form.threshold || "0"),
		targetType: form.targetType,
		startTime: timestampFromDate(new Date(form.startTime)),
		endTime: timestampFromDate(new Date(form.endTime)),
		designatedBuyerIds: isDesignatedTarget(form.targetType)
			? form.designatedBuyerIds
					.split(/[\s,]+/)
					.map((id) => id.trim())
					.filter(Boolean)
			: [],
		totalIssueLimit:
			form.issueLimit.kind === "limited"
				? Number(form.issueLimit.amount)
				: undefined,
	});
	return create(CreateCampaignRequestSchema, { campaign });
}

export function voidVoucherRequest(voucher: { id: string }, reason: string) {
	return create(VoidVoucherRequestSchema, {
		voucherId: voucher.id,
		reason: reason.trim(),
	});
}

export function campaignWriteActions(
	campaign: Pick<AdminCampaign, "issuer">,
	targetType: TargetType | undefined,
) {
	return campaign.issuer.case === "issuerAdminId" &&
		(targetType === TargetType.ALL || targetType === TargetType.DESIGNATED)
		? (["publish", "end", "grant"] as const)
		: ([] as const);
}

export function endResultText(voidedVouchers: number): string {
	return `活動已提前結束，作廢 ${voidedVouchers} 張未使用的券`;
}

export function grantResultText(result: {
	issued: number;
	alreadyHeld: number;
}): string {
	return `新發 ${result.issued} 張，已持有 ${result.alreadyHeld} 人`;
}

export function setSellerQuotaRequest(
	storeId: string,
	maxActiveCampaigns: number,
) {
	return create(SetSellerQuotaRequestSchema, {
		storeId,
		maxActiveCampaigns,
	});
}
