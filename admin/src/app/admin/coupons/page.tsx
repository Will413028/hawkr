"use client";

import { create } from "@bufbuild/protobuf";
import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
	createConnectQueryKey,
	useMutation,
	useQuery,
} from "@connectrpc/connect-query";
import {
	type AdminCampaign,
	type AdminVoucher,
	CouponAdminService,
	IssuerFilterSchema,
	PlatformIssuerSchema,
} from "@hawkr/api/gen/hawkr/admin/coupon/v1alpha1/coupon_pb";
import {
	CampaignStatus,
	DiscountType,
	TargetType,
	VoucherStatus,
} from "@hawkr/api/gen/hawkr/coupon/v1alpha1/coupon_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import {
	couponCampaignStatus,
	couponDiscountType,
	couponTargetType,
	couponVoucherOrigin,
	couponVoucherStatus,
} from "@hawkr/ui-text/keys";
import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { type FormEvent, useState } from "react";
import { CurrencyField } from "@/components/connect/CurrencyField";
import { StoreReference } from "@/components/reference/Reference";
import { buyerSource } from "@/components/search-select/account-source";
import SearchSelect from "@/components/search-select/SearchSelect";
import { anyStoreSource } from "@/components/search-select/store-source";
import type { Choice } from "@/components/search-select/types";
import { useSearchTexts } from "@/components/search-select/use-search-texts";
import {
	Button,
	Dialog,
	StateRow,
	StatusBadge,
	useToast,
} from "@/components/UI";
import { chosenCurrency } from "@/lib/currency-choice";
import { errorMessage, ShownError } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	previousPage,
} from "@/lib/keyset-pages";
import { staffTextOrUnknown } from "@/lib/ui-text";
import { useAvailableCurrencies } from "@/lib/use-available-currencies";
import {
	buildCreateCampaignRequest,
	type CouponCampaignForm,
	couponAmountText,
	isDesignatedTarget,
	platformCampaignTargetType,
	voidVoucherRequest,
} from "./coupon-management";
import "@/styles/pages/Coupons.css";

const PAGE_SIZE = 20;
const EMPTY_FORM: CouponCampaignForm = {
	title: "",
	discount: { kind: "cash", amount: "" },
	threshold: "0",
	currency: undefined,
	targetType: TargetType.ALL,
	designatedBuyers: [],
	startTime: "",
	endTime: "",
	issueLimit: { kind: "unlimited" },
};

function campaignOf(row: AdminCampaign) {
	return row.campaign?.campaign;
}

function campaignTitle(row: AdminCampaign) {
	return campaignOf(row)?.title || "—";
}

function discountSummary(row: AdminCampaign) {
	const campaign = campaignOf(row);
	if (!campaign) return "—";
	const discountType =
		campaign.discount.case === "cash"
			? staffTextOrUnknown(couponDiscountType(DiscountType.CASH))
			: campaign.discount.case === "percent"
				? staffTextOrUnknown(couponDiscountType(DiscountType.PERCENT))
				: staffTextOrUnknown(undefined);
	const value =
		campaign.discount.case === "cash"
			? `${couponAmountText(campaign.discount.value.amount)} 元`
			: campaign.discount.case === "percent"
				? `${campaign.discount.value.percent}%（最高 ${couponAmountText(campaign.discount.value.maxAmount)} 元）`
				: "";
	return `${discountType} ${value}／門檻 ${couponAmountText(campaign.thresholdAmount)} 元`;
}

function campaignPeriod(row: AdminCampaign) {
	const campaign = campaignOf(row);
	if (!campaign?.startTime || !campaign.endTime) return "—";
	return `${formatDateTimeShort(timestampDate(campaign.startTime))} – ${formatDateTimeShort(timestampDate(campaign.endTime))}`;
}

function campaignStatusVariant(
	status: CampaignStatus,
): "success" | "gray" | "warning" {
	if (status === CampaignStatus.ACTIVE) return "success";
	if (status === CampaignStatus.DRAFT) return "warning";
	return "gray";
}

function CampaignRow({ row }: { row: AdminCampaign }) {
	const campaign = row.campaign;
	const status = campaign?.status ?? CampaignStatus.UNSPECIFIED;
	const campaignId = campaign?.campaign?.id;
	return (
		<tr>
			<td>
				{campaignId ? (
					<Link className="cell-main" href={`/admin/coupons/${campaignId}`}>
						{campaignTitle(row)}
					</Link>
				) : (
					campaignTitle(row)
				)}
			</td>
			<td>
				{row.issuer.case === "issuerAdminId" ? (
					"平台"
				) : row.issuer.case === "issuerStoreId" ? (
					<>
						店家 <StoreReference id={row.issuer.value} />
					</>
				) : (
					"—"
				)}
			</td>
			<td>{discountSummary(row)}</td>
			<td>{campaignPeriod(row)}</td>
			<td>
				<StatusBadge variant={campaignStatusVariant(status)}>
					{staffTextOrUnknown(couponCampaignStatus(status))}
				</StatusBadge>
			</td>
		</tr>
	);
}

function voucherTime(voucher: AdminVoucher) {
	const time =
		voucher.voidedTime ??
		voucher.redeemedTime ??
		voucher.lockedTime ??
		voucher.createTime;
	return time ? formatDateTimeShort(timestampDate(time)) : "—";
}

export default function CouponsPage() {
	const queryClient = useQueryClient();
	const { showToast } = useToast();
	const [tab, setTab] = useState<"campaigns" | "buyer">("campaigns");
	const [status, setStatus] = useState<CampaignStatus | null>(null);
	const [issuerKind, setIssuerKind] = useState<"all" | "platform" | "store">(
		"all",
	);
	const [issuerStore, setIssuerStore] = useState<Choice[]>([]);
	const issuerStoreId = issuerStore[0]?.id ?? "";
	const [pageTokens, setPageTokens] = useState(firstPage);
	const [showCreate, setShowCreate] = useState(false);
	const [form, setForm] = useState(EMPTY_FORM);
	const [dialogError, setDialogError] = useState("");
	const [busy, setBusy] = useState(false);
	const [buyer, setBuyer] = useState<Choice[]>([]);
	const buyerId = buyer[0]?.id ?? "";
	const [buyerPageTokens, setBuyerPageTokens] = useState(firstPage);
	const [voidTarget, setVoidTarget] = useState<AdminVoucher | null>(null);
	const [voidReason, setVoidReason] = useState("");
	const list = useQuery(
		CouponAdminService.method.listCampaigns,
		{
			pageSize: PAGE_SIZE,
			pageToken: currentToken(pageTokens),
			status: status ?? undefined,
			issuer:
				issuerKind === "platform"
					? create(IssuerFilterSchema, {
							issuer: {
								case: "platform",
								value: create(PlatformIssuerSchema, {}),
							},
						})
					: issuerKind === "store" && issuerStoreId
						? create(IssuerFilterSchema, {
								issuer: { case: "storeId", value: issuerStoreId },
							})
						: undefined,
		},
		{ enabled: issuerKind !== "store" || issuerStoreId !== "" },
	);
	const buyerList = useQuery(
		CouponAdminService.method.listBuyerVouchers,
		{
			buyerId,
			pageSize: PAGE_SIZE,
			pageToken: currentToken(buyerPageTokens),
			statuses: [],
		},
		{ enabled: buyerId !== "" },
	);
	const { currencies, error: currenciesError } = useAvailableCurrencies();
	const createCampaign = useMutation(CouponAdminService.method.createCampaign);
	const voidVoucher = useMutation(CouponAdminService.method.voidVoucher);
	const campaigns = list.data?.campaigns ?? [];
	const vouchers = buyerList.data?.vouchers ?? [];
	const nextCampaignPage = list.data?.nextPageToken ?? "";
	const campaignPage = currentPage(pageTokens);
	const nextBuyerPage = buyerList.data?.nextPageToken ?? "";
	const buyerPage = currentPage(buyerPageTokens);

	const changeCampaignFilter = (change: () => void) => {
		change();
		setPageTokens(firstPage);
	};

	const search = useSearchTexts();

	const submitCampaign = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (busy) return;
		if (
			isDesignatedTarget(form.targetType) &&
			search.block("coupon-designated-buyers")
		)
			return;
		const title = form.title.trim();
		const amount =
			form.discount.kind === "cash"
				? Number(form.discount.amount)
				: Number(form.discount.maxDiscount);
		const start = new Date(form.startTime);
		const end = new Date(form.endTime);
		if (
			!title ||
			!Number.isInteger(amount) ||
			amount < 1 ||
			!Number.isInteger(Number(form.threshold)) ||
			Number(form.threshold) < 0 ||
			Number.isNaN(start.getTime()) ||
			Number.isNaN(end.getTime()) ||
			end <= start
		) {
			setDialogError("請檢查名稱、金額與活動期間");
			return;
		}
		if (
			form.discount.kind === "percent" &&
			(!Number.isInteger(Number(form.discount.percent)) ||
				Number(form.discount.percent) < 1 ||
				Number(form.discount.percent) > 99)
		) {
			setDialogError("百分比須介於 1 至 99");
			return;
		}
		if (
			form.issueLimit.kind === "limited" &&
			(!Number.isInteger(Number(form.issueLimit.amount)) ||
				Number(form.issueLimit.amount) < 1)
		) {
			setDialogError("發放上限至少為 1；若不限請選擇不限");
			return;
		}
		if (
			isDesignatedTarget(form.targetType) &&
			form.designatedBuyers.length === 0
		) {
			setDialogError("請選擇指定買家");
			return;
		}
		const currency = chosenCurrency(currencies, form.currency);
		if (currency === undefined) {
			setDialogError(
				currenciesError ? errorMessage(currenciesError) : "請選擇活動幣別",
			);
			return;
		}
		setBusy(true);
		setDialogError("");
		try {
			await createCampaign.mutateAsync({
				campaign: buildCreateCampaignRequest({
					...form,
					currency,
				}).campaign,
			});
			void queryClient.invalidateQueries({
				queryKey: createConnectQueryKey({
					schema: CouponAdminService.method.listCampaigns,
					cardinality: undefined,
				}),
			});
			showToast("平台活動已建立", "success");
			setShowCreate(false);
			setForm(EMPTY_FORM);
		} catch (error) {
			setDialogError(errorMessage(error));
		} finally {
			setBusy(false);
		}
	};

	const submitVoid = async (event: FormEvent<HTMLFormElement>) => {
		event.preventDefault();
		if (!voidTarget || !voidReason.trim() || busy) return;
		setBusy(true);
		setDialogError("");
		try {
			await voidVoucher.mutateAsync(voidVoucherRequest(voidTarget, voidReason));
			void queryClient.invalidateQueries({
				queryKey: createConnectQueryKey({
					schema: CouponAdminService.method.listBuyerVouchers,
					cardinality: undefined,
				}),
			});
			showToast("優惠券已作廢", "success");
			setVoidTarget(null);
			setVoidReason("");
		} catch (error) {
			setDialogError(errorMessage(error));
		} finally {
			setBusy(false);
		}
	};

	return (
		<div>
			<div className="page-header">
				<div>
					<h1 className="page-title">優惠券</h1>
					<p className="page-subtitle">
						管理平台活動、查詢買家持券並處理營運作廢。
					</p>
				</div>
				{tab === "campaigns" ? (
					<div className="header-actions">
						<Button
							variant="primary"
							icon={<MaterialSymbol name="add" />}
							onClick={() => {
								setDialogError("");
								search.bind("coupon-designated-buyers").onTextChange("");
								setShowCreate(true);
							}}
						>
							建立平台活動
						</Button>
					</div>
				) : null}
			</div>
			<div role="tablist" aria-label="優惠券管理分頁" className="coupon-tabs">
				<button
					type="button"
					role="tab"
					aria-selected={tab === "campaigns"}
					onClick={() => setTab("campaigns")}
				>
					活動
				</button>
				<button
					type="button"
					role="tab"
					aria-selected={tab === "buyer"}
					onClick={() => setTab("buyer")}
				>
					買家持券查詢
				</button>
			</div>
			{tab === "campaigns" ? (
				<>
					<div className="coupon-filters">
						<label>
							狀態
							<select
								className="form-input"
								value={status ?? ""}
								onChange={(event) =>
									changeCampaignFilter(() =>
										setStatus(
											event.target.value === ""
												? null
												: (Number(event.target.value) as CampaignStatus),
										),
									)
								}
							>
								<option value="">全部</option>
								{[
									CampaignStatus.DRAFT,
									CampaignStatus.ACTIVE,
									CampaignStatus.ENDED,
								].map((item) => (
									<option value={item} key={item}>
										{staffTextOrUnknown(couponCampaignStatus(item))}
									</option>
								))}
							</select>
						</label>
						<label>
							發行者
							<select
								className="form-input"
								value={issuerKind}
								onChange={(event) =>
									changeCampaignFilter(() =>
										setIssuerKind(event.target.value as typeof issuerKind),
									)
								}
							>
								<option value="all">全部</option>
								<option value="platform">平台</option>
								<option value="store">店家</option>
							</select>
						</label>
						{issuerKind === "store" ? (
							<SearchSelect
								{...search.bind("coupon-issuer-store")}
								label="店家"
								source={anyStoreSource}
								value={issuerStore}
								onChange={(next) =>
									changeCampaignFilter(() => setIssuerStore(next))
								}
							/>
						) : null}
					</div>
					<div className="table-container" style={{ overflowX: "auto" }}>
						<table className="data-table">
							<thead>
								<tr>
									<th>名稱</th>
									<th>發行者</th>
									<th>折扣／門檻</th>
									<th>期間</th>
									<th>狀態</th>
								</tr>
							</thead>
							<tbody>
								{issuerKind === "store" && !issuerStoreId ? (
									<tr>
										<td colSpan={5} className="adm-state-row">
											選擇店家後查詢活動
										</td>
									</tr>
								) : (
									<StateRow
										loading={list.isLoading}
										error={
											list.isError
												? new ShownError(errorMessage(list.error))
												: null
										}
										empty={campaigns.length === 0}
										emptyText="目前沒有符合條件的活動"
										colSpan={5}
										onRetry={() => void list.refetch()}
									>
										{campaigns.map((row) => (
											<CampaignRow key={row.campaign?.campaign?.id} row={row} />
										))}
									</StateRow>
								)}
							</tbody>
						</table>
					</div>
					{campaignPage > 1 || nextCampaignPage ? (
						<div className="coupon-pagination">
							<Button
								variant="outline"
								size="sm"
								disabled={campaignPage === 1}
								onClick={() => setPageTokens(previousPage(pageTokens))}
							>
								上一頁
							</Button>
							<span>第 {campaignPage} 頁</span>
							<Button
								variant="outline"
								size="sm"
								disabled={!nextCampaignPage}
								onClick={() =>
									setPageTokens(nextPage(pageTokens, nextCampaignPage))
								}
							>
								下一頁
							</Button>
						</div>
					) : null}
				</>
			) : (
				<>
					<div className="coupon-buyer-search">
						<SearchSelect
							{...search.bind("coupon-buyer")}
							label="買家"
							source={buyerSource}
							value={buyer}
							onChange={(next) => {
								setBuyer(next);
								setBuyerPageTokens(firstPage);
							}}
						/>
					</div>
					<div className="table-container" style={{ overflowX: "auto" }}>
						<table className="data-table">
							<thead>
								<tr>
									<th>活動</th>
									<th>狀態</th>
									<th>來源</th>
									<th>訂單編號</th>
									<th>時間</th>
									<th>操作</th>
								</tr>
							</thead>
							<tbody>
								{!buyerId ? (
									<tr>
										<td colSpan={6} className="adm-state-row">
											選擇買家後查詢持有的優惠券
										</td>
									</tr>
								) : (
									<StateRow
										loading={buyerList.isLoading}
										error={
											buyerList.isError
												? new ShownError(errorMessage(buyerList.error))
												: null
										}
										empty={vouchers.length === 0}
										emptyText="此買家目前沒有符合條件的優惠券"
										colSpan={6}
										onRetry={() => void buyerList.refetch()}
									>
										{vouchers.map((voucher) => (
											<tr key={voucher.id}>
												<td>
													{voucher.campaign?.title ?? "—"}
													<div className="cell-sub">券 ID：{voucher.id}</div>
												</td>
												<td>
													{staffTextOrUnknown(
														couponVoucherStatus(voucher.status),
													)}
													{voucher.expired ? "（已逾期）" : ""}
												</td>
												<td>
													{staffTextOrUnknown(
														couponVoucherOrigin(voucher.origin),
													)}
												</td>
												<td>
													{voucher.orderNos.length > 0
														? voucher.orderNos.join(", ")
														: "—"}
												</td>
												<td>{voucherTime(voucher)}</td>
												<td>
													{voucher.status === VoucherStatus.AVAILABLE ||
													voucher.status === VoucherStatus.LOCKED ? (
														<Button
															size="sm"
															variant="danger"
															onClick={() => {
																setDialogError("");
																setVoidReason("");
																setVoidTarget(voucher);
															}}
														>
															作廢
														</Button>
													) : (
														"—"
													)}
												</td>
											</tr>
										))}
									</StateRow>
								)}
							</tbody>
						</table>
					</div>
					{buyerId && (buyerPage > 1 || nextBuyerPage) ? (
						<div className="coupon-pagination">
							<Button
								variant="outline"
								size="sm"
								disabled={buyerPage === 1}
								onClick={() =>
									setBuyerPageTokens(previousPage(buyerPageTokens))
								}
							>
								上一頁
							</Button>
							<span>第 {buyerPage} 頁</span>
							<Button
								variant="outline"
								size="sm"
								disabled={!nextBuyerPage}
								onClick={() =>
									setBuyerPageTokens(nextPage(buyerPageTokens, nextBuyerPage))
								}
							>
								下一頁
							</Button>
						</div>
					) : null}
				</>
			)}
			{showCreate ? (
				<Dialog
					title="建立平台活動"
					closeLabel="關閉建立平台活動視窗"
					maxWidth={620}
					onClose={() => setShowCreate(false)}
					busy={busy}
					form={{ onSubmit: submitCampaign }}
					footer={
						<>
							<Button
								type="button"
								variant="outline"
								onClick={() => setShowCreate(false)}
								disabled={busy}
							>
								取消
							</Button>
							<Button type="submit" variant="primary" loading={busy}>
								{busy ? "建立中…" : "建立活動"}
							</Button>
						</>
					}
				>
					<div className="coupon-form-grid">
						<label>
							活動名稱
							<input
								className="form-input"
								value={form.title}
								onChange={(e) =>
									setForm((f) => ({ ...f, title: e.target.value }))
								}
								required
								maxLength={100}
								disabled={busy}
							/>
						</label>
						<label>
							折扣方式
							<select
								className="form-input"
								value={form.discount.kind}
								disabled={busy}
								onChange={(e) =>
									setForm((f) => ({
										...f,
										discount:
											e.target.value === "percent"
												? { kind: "percent", percent: "", maxDiscount: "" }
												: { kind: "cash", amount: "" },
									}))
								}
							>
								<option value="cash">
									{staffTextOrUnknown(couponDiscountType(DiscountType.CASH))}
								</option>
								<option value="percent">
									{staffTextOrUnknown(couponDiscountType(DiscountType.PERCENT))}
								</option>
							</select>
						</label>
						{form.discount.kind === "cash" ? (
							<label>
								折抵金額（元）
								<input
									className="form-input"
									type="number"
									min="1"
									step="1"
									value={form.discount.amount}
									disabled={busy}
									onChange={(e) =>
										setForm((f) => ({
											...f,
											discount:
												f.discount.kind === "cash"
													? { ...f.discount, amount: e.target.value }
													: f.discount,
										}))
									}
								/>
							</label>
						) : (
							<>
								<label>
									折抵百分比
									<input
										className="form-input"
										type="number"
										min="1"
										max="99"
										step="1"
										value={form.discount.percent}
										disabled={busy}
										onChange={(e) =>
											setForm((f) => ({
												...f,
												discount:
													f.discount.kind === "percent"
														? { ...f.discount, percent: e.target.value }
														: f.discount,
											}))
										}
									/>
								</label>
								<label>
									最高折抵金額（元）
									<input
										className="form-input"
										type="number"
										min="1"
										step="1"
										value={form.discount.maxDiscount}
										disabled={busy}
										onChange={(e) =>
											setForm((f) => ({
												...f,
												discount:
													f.discount.kind === "percent"
														? { ...f.discount, maxDiscount: e.target.value }
														: f.discount,
											}))
										}
									/>
								</label>
							</>
						)}
						<CurrencyField
							label="活動幣別"
							available={currencies}
							picked={form.currency}
							onPick={(currency) => setForm((f) => ({ ...f, currency }))}
							disabled={busy}
							className="coupon-full-row"
							selectClassName="form-input"
						/>
						<label>
							消費門檻（元）
							<input
								className="form-input"
								type="number"
								min="0"
								step="1"
								value={form.threshold}
								disabled={busy}
								onChange={(e) =>
									setForm((f) => ({ ...f, threshold: e.target.value }))
								}
							/>
						</label>
						<label>
							活動對象
							<select
								className="form-input"
								value={form.targetType}
								disabled={busy}
								onChange={(e) => {
									const targetType = platformCampaignTargetType(
										Number(e.target.value),
									);
									if (targetType === undefined) return;
									setForm((f) => ({ ...f, targetType }));
								}}
							>
								{[TargetType.ALL, TargetType.DESIGNATED].map((item) => (
									<option key={item} value={item}>
										{staffTextOrUnknown(couponTargetType(item))}
									</option>
								))}
							</select>
						</label>
						{isDesignatedTarget(form.targetType) ? (
							<div className="coupon-full-row">
								<SearchSelect
									{...search.bind("coupon-designated-buyers")}
									label="指定買家"
									source={buyerSource}
									value={form.designatedBuyers}
									multiple
									disabled={busy}
									onChange={(designatedBuyers) =>
										setForm((f) => ({ ...f, designatedBuyers }))
									}
								/>
							</div>
						) : null}
						<label>
							開始時間
							<input
								className="form-input"
								type="datetime-local"
								value={form.startTime}
								disabled={busy}
								onChange={(e) =>
									setForm((f) => ({ ...f, startTime: e.target.value }))
								}
							/>
						</label>
						<label>
							結束時間
							<input
								className="form-input"
								type="datetime-local"
								value={form.endTime}
								disabled={busy}
								onChange={(e) =>
									setForm((f) => ({ ...f, endTime: e.target.value }))
								}
							/>
						</label>
						<fieldset className="coupon-full-row">
							<legend>發放上限</legend>
							<label>
								<input
									type="radio"
									checked={form.issueLimit.kind === "unlimited"}
									disabled={busy}
									onChange={() =>
										setForm((f) => ({
											...f,
											issueLimit: { kind: "unlimited" },
										}))
									}
								/>{" "}
								不限
							</label>
							<label>
								<input
									type="radio"
									checked={form.issueLimit.kind === "limited"}
									disabled={busy}
									onChange={() =>
										setForm((f) => ({
											...f,
											issueLimit: { kind: "limited", amount: "" },
										}))
									}
								/>{" "}
								設定數量
							</label>
							{form.issueLimit.kind === "limited" ? (
								<input
									aria-label="發放張數上限"
									className="form-input"
									type="number"
									min="1"
									step="1"
									value={form.issueLimit.amount}
									disabled={busy}
									onChange={(e) =>
										setForm((f) => ({
											...f,
											issueLimit:
												f.issueLimit.kind === "limited"
													? { ...f.issueLimit, amount: e.target.value }
													: f.issueLimit,
										}))
									}
								/>
							) : null}
						</fieldset>
					</div>
					{dialogError ? <p role="alert">{dialogError}</p> : null}
				</Dialog>
			) : null}
			{voidTarget ? (
				<Dialog
					title="作廢優惠券"
					closeLabel="關閉作廢優惠券視窗"
					tone="warning"
					onClose={() => setVoidTarget(null)}
					busy={busy}
					form={{ onSubmit: submitVoid }}
					footer={
						<>
							<Button
								type="button"
								variant="outline"
								onClick={() => setVoidTarget(null)}
								disabled={busy}
							>
								取消
							</Button>
							<Button
								type="submit"
								variant="danger"
								loading={busy}
								disabled={busy || !voidReason.trim()}
							>
								確認作廢
							</Button>
						</>
					}
				>
					<p>券 ID：{voidTarget.id}</p>
					<div className="form-row">
						<label htmlFor="coupon-void-reason">作廢原因（必填）</label>
						<textarea
							id="coupon-void-reason"
							className="form-input"
							rows={3}
							maxLength={255}
							value={voidReason}
							disabled={busy}
							onChange={(e) => setVoidReason(e.target.value)}
						/>
					</div>
					{dialogError ? <p role="alert">{dialogError}</p> : null}
				</Dialog>
			) : null}
		</div>
	);
}
