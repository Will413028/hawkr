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
import {
	MoneyError,
	type MoneyValue,
	minorToMoney,
	moneyToMinor,
} from "@hawkr/api/proto/money";
import type { Choice } from "@/components/search-select/types";
import { requireCurrency } from "@/lib/currency-choice";

export type CouponCampaignForm = {
	title: string;
	discount:
		| { kind: "cash"; amount: string }
		| { kind: "percent"; percent: string; maxDiscount: string };
	threshold: string;
	currency: string | undefined;
	targetType: TargetType.ALL | TargetType.DESIGNATED;
	designatedBuyers: readonly Choice[];
	startTime: string;
	endTime: string;
	issueLimit: { kind: "unlimited" } | { kind: "limited"; amount: string };
};

export function couponAmountText(money: MoneyValue | undefined): string {
	if (money === undefined) throw new MoneyError("amount is missing");
	return moneyToMinor(money).toString();
}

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
	const currency = requireCurrency(form.currency);
	const discount =
		form.discount.kind === "cash"
			? {
					case: "cash" as const,
					value: create(CashDiscountSchema, {
						amount: minorToMoney(currency, BigInt(form.discount.amount)),
					}),
				}
			: {
					case: "percent" as const,
					value: create(PercentDiscountSchema, {
						percent: Number(form.discount.percent),
						maxAmount: minorToMoney(
							currency,
							BigInt(form.discount.maxDiscount),
						),
					}),
				};
	const campaign = create(AdminCampaignInputSchema, {
		title: form.title.trim(),
		discount,
		thresholdAmount: minorToMoney(currency, BigInt(form.threshold || "0")),
		targetType: form.targetType,
		startTime: timestampFromDate(new Date(form.startTime)),
		endTime: timestampFromDate(new Date(form.endTime)),
		designatedBuyerIds: isDesignatedTarget(form.targetType)
			? form.designatedBuyers.map((buyer) => buyer.id)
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
