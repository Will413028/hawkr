"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	createConnectQueryKey,
	useMutation,
	useQuery,
} from "@connectrpc/connect-query";
import {
	type AdminCampaign,
	CouponAdminService,
} from "@hawkr/api/gen/hawkr/admin/coupon/v1alpha1/coupon_pb";
import {
	CampaignStatus,
	DiscountType,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import {
	couponCampaignStatus,
	couponDiscountType,
	couponTargetType,
} from "@hawkr/ui-text/keys";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";
import { DetailCardShell } from "@/app/admin/merchants/[id]/DetailCardShell";
import {
	BuyerReference,
	StoreReference,
} from "@/components/reference/Reference";
import { buyerSource } from "@/components/search-select/account-source";
import SearchSelect from "@/components/search-select/SearchSelect";
import type { Choice } from "@/components/search-select/types";
import { useSearchTexts } from "@/components/search-select/use-search-texts";
import { Button, Dialog, useToast } from "@/components/UI";
import { errorMessage } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import { staffTextOrUnknown } from "@/lib/ui-text";
import {
	campaignWriteActions,
	couponAmountText,
	endResultText,
	grantResultText,
	isDesignatedTarget,
} from "../coupon-management";
import "@/styles/pages/Coupons.css";

function campaignTitle(campaign: AdminCampaign) {
	return campaign.campaign?.campaign?.title ?? "優惠券活動";
}

function targetText(campaign: AdminCampaign) {
	const targetType = campaign.campaign?.campaign?.targetType;
	return targetType === undefined
		? "未知"
		: staffTextOrUnknown(couponTargetType(targetType));
}

function discountText(campaign: AdminCampaign) {
	const rule = campaign.campaign?.campaign;
	if (!rule) return "—";
	if (rule.discount.case === "cash") {
		return `${staffTextOrUnknown(couponDiscountType(DiscountType.CASH))} ${couponAmountText(rule.discount.value.amount)} 元`;
	}
	if (rule.discount.case === "percent") {
		return `${staffTextOrUnknown(couponDiscountType(DiscountType.PERCENT))} ${rule.discount.value.percent}%（最高折抵 ${couponAmountText(rule.discount.value.maxAmount)} 元）`;
	}
	return staffTextOrUnknown(undefined);
}

function campaignPeriod(campaign: AdminCampaign) {
	const rule = campaign.campaign?.campaign;
	if (!rule?.startTime || !rule.endTime) return "—";
	return `${formatDateTimeShort(timestampDate(rule.startTime))} – ${formatDateTimeShort(timestampDate(rule.endTime))}`;
}

export default function CouponCampaignDetailPage() {
	const params = useParams<{ id: string }>();
	const campaignId = params.id;
	const router = useRouter();
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const [showEnd, setShowEnd] = useState(false);
	const [showGrant, setShowGrant] = useState(false);
	const [reason, setReason] = useState("");
	const [buyers, setBuyers] = useState<Choice[]>([]);
	const [actionError, setActionError] = useState("");
	const [ending, setEnding] = useState(false);
	const [granting, setGranting] = useState(false);
	const [endResult, setEndResult] = useState("");
	const [grantResult, setGrantResult] = useState("");
	const detail = useQuery(CouponAdminService.method.getCampaign, {
		campaignId,
	});
	const publish = useMutation(CouponAdminService.method.publishCampaign);
	const end = useMutation(CouponAdminService.method.endCampaign);
	const grant = useMutation(CouponAdminService.method.grantVouchers);
	const data = detail.data;
	const campaign = data?.campaign;
	const rules = campaign?.campaign?.campaign;
	const writeActions = campaign
		? campaignWriteActions(campaign, rules?.targetType)
		: [];
	const isPlatform = writeActions.length > 0;
	const isDesignated = isDesignatedTarget(rules?.targetType);
	const invalidate = async () => {
		await Promise.all([
			queryClient.invalidateQueries({
				queryKey: createConnectQueryKey({
					schema: CouponAdminService.method.getCampaign,
					cardinality: undefined,
				}),
			}),
			queryClient.invalidateQueries({
				queryKey: createConnectQueryKey({
					schema: CouponAdminService.method.listCampaigns,
					cardinality: undefined,
				}),
			}),
		]);
	};

	const submitPublish = async () => {
		setActionError("");
		try {
			await publish.mutateAsync({ campaignId });
			await invalidate();
			showToast("活動已發布", "success");
		} catch (error) {
			setActionError(errorMessage(error));
		}
	};

	const submitEnd = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (!reason.trim() || ending) return;
		setEnding(true);
		setActionError("");
		try {
			const result = await end.mutateAsync({
				campaignId,
				reason: reason.trim(),
			});
			const text = endResultText(result.voidedVouchers);
			setEndResult(text);
			await invalidate();
			showToast(text, "success");
			setShowEnd(false);
			setReason("");
		} catch (error) {
			setActionError(errorMessage(error));
		} finally {
			setEnding(false);
		}
	};

	const search = useSearchTexts();

	const submitGrant = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		const buyerIds = buyers.map((buyer) => buyer.id);
		if (buyerIds.length === 0 || granting) return;
		if (search.block("coupon-grant-buyers")) return;
		setGranting(true);
		setActionError("");
		try {
			const result = await grant.mutateAsync({ campaignId, buyerIds });
			const text = grantResultText(result);
			setGrantResult(text);
			await invalidate();
			showToast(text, "success");
			setShowGrant(false);
			setBuyers([]);
		} catch (error) {
			setActionError(errorMessage(error));
		} finally {
			setGranting(false);
		}
	};

	if (detail.isLoading)
		return (
			<div className="coupon-page-state">
				<MaterialSymbol name="progress_activity" />
				<p>載入活動資料中...</p>
			</div>
		);
	if (detail.isError || !data || !campaign || !rules)
		return (
			<div className="coupon-page-state" role="alert">
				<p>
					{detail.isError ? errorMessage(detail.error) : "找不到優惠券活動"}
				</p>
				{detail.isError ? (
					<Button variant="outline" onClick={() => void detail.refetch()}>
						重試
					</Button>
				) : (
					<Button
						variant="outline"
						onClick={() => router.push("/admin/coupons")}
					>
						返回活動列表
					</Button>
				)}
			</div>
		);
	const status = campaign.campaign?.status ?? CampaignStatus.UNSPECIFIED;

	return (
		<div>
			<div className="page-header">
				<div>
					<Link href="/admin/coupons">優惠券</Link>
					<h1 className="page-title">{campaignTitle(campaign)}</h1>
					<p className="page-subtitle">
						活動 ID：{rules.id} ·{" "}
						{campaign.issuer.case === "issuerAdminId" ? (
							"平台活動"
						) : campaign.issuer.case === "issuerStoreId" ? (
							<>
								店家 <StoreReference id={campaign.issuer.value} /> 發行
							</>
						) : (
							"未知發行者"
						)}
					</p>
				</div>
			</div>
			{actionError ? <p role="alert">{actionError}</p> : null}
			{endResult ? <p role="status">{endResult}</p> : null}
			{grantResult ? <p role="status">{grantResult}</p> : null}
			<div className="detail-content-grid">
				<div className="detail-left-column">
					<DetailCardShell
						titleId="coupon-rules-title"
						icon="sell"
						title="活動規則"
						className="coupon-rules-card"
						badge={{
							label: staffTextOrUnknown(couponCampaignStatus(status)),
							variant:
								status === CampaignStatus.ACTIVE
									? "success"
									: status === CampaignStatus.DRAFT
										? "warning"
										: "gray",
						}}
					>
						<dl className="info-grid">
							<div className="info-field">
								<dt>折扣方式</dt>
								<dd>{discountText(campaign)}</dd>
							</div>
							<div className="info-field">
								<dt>消費門檻</dt>
								<dd>{couponAmountText(rules.thresholdAmount)} 元</dd>
							</div>
							<div className="info-field">
								<dt>活動對象</dt>
								<dd>{targetText(campaign)}</dd>
							</div>
							<div className="info-field">
								<dt>活動期間</dt>
								<dd>{campaignPeriod(campaign)}</dd>
							</div>
							<div className="info-field">
								<dt>發放上限</dt>
								<dd>
									{campaign.campaign?.totalIssueLimit === undefined
										? "不限"
										: String(campaign.campaign.totalIssueLimit)}
								</dd>
							</div>
							<div className="info-field">
								<dt>已發數量</dt>
								<dd>{campaign.campaign?.issuedCount ?? 0}</dd>
							</div>
						</dl>
					</DetailCardShell>
					{isDesignated ? (
						<DetailCardShell
							titleId="coupon-designated-title"
							icon="group"
							title="指定名單"
							className="coupon-designated-card"
						>
							<ul className="coupon-designated-list">
								{data.designatedBuyerIds.map((buyerId) => (
									<li key={buyerId}>
										<BuyerReference id={buyerId} />
									</li>
								))}
							</ul>
							{data.designatedBuyerIds.length === 0 ? (
								<p>此活動沒有指定買家</p>
							) : null}
						</DetailCardShell>
					) : null}
				</div>
				<div className="detail-right-column">
					<DetailCardShell
						titleId="coupon-stats-title"
						icon="bar_chart"
						title="持券統計"
						className="coupon-stats-card"
					>
						<div className="coupon-stats-grid">
							<div>
								<span>可用</span>
								<strong>{data.availableCount}</strong>
							</div>
							<div>
								<span>鎖定</span>
								<strong>{data.lockedCount}</strong>
							</div>
							<div>
								<span>已用</span>
								<strong>{data.redeemedCount}</strong>
							</div>
							<div>
								<span>作廢</span>
								<strong>{data.voidedCount}</strong>
							</div>
						</div>
					</DetailCardShell>
					{isPlatform ? (
						<DetailCardShell
							titleId="coupon-actions-title"
							icon="settings"
							title="活動操作"
							className="coupon-actions-card"
						>
							<div className="coupon-detail-actions">
								<Button
									variant="primary"
									disabled={
										status !== CampaignStatus.DRAFT || publish.isPending
									}
									loading={publish.isPending}
									onClick={() => void submitPublish()}
								>
									發布
								</Button>
								<Button
									variant="danger"
									disabled={status !== CampaignStatus.ACTIVE}
									onClick={() => {
										setActionError("");
										setShowEnd(true);
									}}
								>
									提前結束
								</Button>
								<Button
									variant="outline"
									disabled={!isDesignated || status !== CampaignStatus.ACTIVE}
									onClick={() => {
										setActionError("");
										setGrantResult("");
										search.reset();
										setShowGrant(true);
									}}
								>
									指定發放
								</Button>
							</div>
							{status !== CampaignStatus.DRAFT ? (
								<p>只有草稿活動可以發布。</p>
							) : null}
							{!isDesignated || status !== CampaignStatus.ACTIVE ? (
								<p>指定發放僅適用進行中的指定名單活動。</p>
							) : null}
						</DetailCardShell>
					) : (
						<DetailCardShell
							titleId="coupon-readonly-title"
							icon="visibility"
							title="唯讀活動"
							className="coupon-readonly-card"
						>
							<p>店家活動由店家管理；平台不提供活動寫入操作。</p>
						</DetailCardShell>
					)}
				</div>
			</div>
			{showEnd ? (
				<Dialog
					title="提前結束活動"
					closeLabel="關閉提前結束活動視窗"
					tone="warning"
					maxWidth={520}
					onClose={() => setShowEnd(false)}
					busy={ending}
					form={{ onSubmit: submitEnd }}
					footer={
						<>
							<Button
								type="button"
								variant="outline"
								onClick={() => setShowEnd(false)}
								disabled={ending}
							>
								取消
							</Button>
							<Button
								type="submit"
								variant="danger"
								loading={ending}
								disabled={ending || !reason.trim()}
							>
								確認提前結束
							</Button>
						</>
					}
				>
					<p>鎖定中的券照常完成，未使用的券會作廢</p>
					<div className="form-row">
						<label htmlFor="coupon-end-reason">提前結束原因（必填）</label>
						<textarea
							id="coupon-end-reason"
							className="form-input"
							rows={3}
							maxLength={255}
							value={reason}
							disabled={ending}
							onChange={(event) => setReason(event.target.value)}
						/>
					</div>
					{actionError ? <p role="alert">{actionError}</p> : null}
				</Dialog>
			) : null}
			{showGrant ? (
				<Dialog
					title="指定發放優惠券"
					closeLabel="關閉指定發放視窗"
					maxWidth={520}
					onClose={() => setShowGrant(false)}
					busy={granting}
					form={{ onSubmit: submitGrant }}
					footer={
						<>
							<Button
								type="button"
								variant="outline"
								onClick={() => setShowGrant(false)}
								disabled={granting}
							>
								取消
							</Button>
							<Button
								type="submit"
								variant="primary"
								loading={granting}
								disabled={granting || buyers.length === 0}
							>
								確認發放
							</Button>
						</>
					}
				>
					<SearchSelect
						{...search.bind("coupon-grant-buyers")}
						label="發放對象（買家）"
						source={buyerSource}
						value={buyers}
						multiple
						disabled={granting}
						onChange={setBuyers}
					/>
					{actionError ? <p role="alert">{actionError}</p> : null}
				</Dialog>
			) : null}
		</div>
	);
}
