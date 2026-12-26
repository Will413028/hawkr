"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { ProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	OrderStatus,
	type SellerOrderListItem,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import EmptyStatePanel from "@/components/shared/EmptyStatePanel";
import Link from "@/components/shared/Link";
import Button from "@/components/ui/Button";
import {
	formatOrderMoney,
	orderStatusText,
} from "@/features/orders/components/orderPresentation";
import {
	SellerMobileDisclosureIcon,
	SellerMobileDisclosureList,
} from "@/features/seller-center/components/SellerMobileDisclosureList";
import {
	orderProductText,
	orderQuantityText,
} from "@/features/seller-center/orders/sellerOrderPresentation";
import { useZoneIdentity } from "@/lib/auth/zone-identity";
import { taipeiParts } from "@/lib/date/taipei";
import { useSellerDashboard } from "@/lib/hooks/useSellerDashboard";
import { useSellerOrderList } from "@/lib/hooks/useSellerOrders";
import { useMyProductCount } from "@/lib/hooks/useSellerProducts";
import { useMyOnboarding, useSellerSelf } from "@/lib/hooks/useSellerSelf";
import {
	type UiText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { CERT_PAGE_HREF, useCertGate } from "@/lib/seller/cert-gate";
import {
	periodGrowthPercent,
	periodLabel,
	type SellerDashboard,
} from "@/lib/seller/dashboard";
import { paymentBannerCopy } from "@/lib/seller/payment-account";
import { SellerTableSkeletonRows } from "../components/SellerSkeletons";
import { StatCard } from "../components/StatCard";
import OnboardingProgressCard from "./OnboardingProgressCard";

const SELLER_ORDERS_PENDING_HREF = "/seller-center/orders?tab=pending";
const SELLER_ORDERS_IN_TRANSIT_HREF = "/seller-center/orders?tab=in_transit";
const SELLER_ORDERS_AFTER_SALES_HREF = "/seller-center/orders?tab=after_sales";

export default function DashboardPage() {
	const storefrontText = useTranslations("content.storefront");
	const tError = useTranslations("errors.sellerDashboard");
	const tOrders = useTranslations("sellerOrders");
	const tAfterSales = useTranslations("afterSales");
	const tDashboard = useTranslations("sellerCenter.dashboard");
	const identity = useZoneIdentity();
	const pendingShip = useSellerOrderList({ statuses: [OrderStatus.PAID] });
	const certGate = useCertGate();

	const { data: self } = useSellerSelf();
	const { onboarding, loading: onboardingLoading } = useMyOnboarding();
	const ut = useUiText();
	const paymentAccount = certGate.paymentAccount;
	const paymentBanner = paymentBannerCopy(ut, paymentAccount, onboarding);
	const {
		data: dash,
		loadFailed: dashLoadFailed,
		refresh: refreshDashboard,
	} = useSellerDashboard();
	const todosPhase = todosPhaseOf(dash, dashLoadFailed);
	const dashLoading = todosPhase === "loading";
	const todosUnknown = todosPhase === "unknown";
	const { data: activeCount } = useMyProductCount({
		status: ProductStatus.ACTIVE,
	});
	const productCount = activeCount?.count ?? null;

	const greeting = self?.store?.storeName || identity.nickname || "賣家";
	const todayLabel = formatToday();

	const stats = buildStats(dash);
	const todos = React.useMemo(() => {
		const count = dash?.orderStatusCounts?.aftersalesCount ?? 0;
		const list = buildTodos(dash);
		if (count > 0) {
			list.push({
				id: "after-sales",
				title: tAfterSales("dashboardTodo", { count }),
				action: tAfterSales("dashboardAction"),
				href: SELLER_ORDERS_AFTER_SALES_HREF,
				urgent: true,
			});
		}
		return list;
	}, [dash, tAfterSales]);

	return (
		<div className="seller-dashboard">
			<header className="seller-dashboard__head">
				<div>
					<h1>賣家總覽</h1>
					<div className="seller-dashboard__head-meta">
						歡迎回來，{greeting}
						<span>·</span>
						{todayLabel}
					</div>
				</div>
				<Button
					href="/seller-center/posts/new"
					className="seller-page-header-cta"
				>
					＋ 發布動態
				</Button>
			</header>

			{paymentBanner?.badge && (
				<div className="seller-banner">
					<div className="seller-banner__text">
						<strong>{paymentBanner.badge}</strong>
						<span>{paymentBanner.description}</span>
					</div>
					<Button
						href={CERT_PAGE_HREF}
						color="warning"
						size="sm"
						className="flex-none"
					>
						前往處理
					</Button>
				</div>
			)}

			{dashLoadFailed && (
				<div className="seller-banner">
					<div className="seller-banner__text">
						<strong>{tError("loadFailed")}</strong>
					</div>
					<Button
						onClick={() => void refreshDashboard()}
						color="warning"
						size="sm"
						className="flex-none"
					>
						重試
					</Button>
				</div>
			)}

			<OnboardingProgressCard
				self={self}
				onboarding={onboarding}
				onboardingLoading={onboardingLoading}
				productCount={productCount}
			/>

			<div className="seller-dashboard__top">
				<section className="seller-card">
					<div className="seller-card__head">
						<h2>今日待辦</h2>
						{dashLoading ? null : (
							<small>{todosUnknown ? UNSET_TEXT : todos.length} 項待處理</small>
						)}
					</div>
					{todos.length === 0 && !dashLoading && !todosUnknown && (
						<EmptyStatePanel
							icon="trophy"
							title="目前沒有待辦事項"
							description={storefrontText("sellerAllDone")}
							className="seller-empty seller-empty--todos"
							iconSize={128}
						/>
					)}
					{todos.length > 0 && (
						<div className="seller-todos">
							{todos.map((t) => (
								<Link
									key={t.id}
									href={t.href}
									className={
										t.urgent
											? "seller-todo seller-todo--urgent"
											: "seller-todo seller-todo--quiet"
									}
								>
									<span className="seller-todo__dot" />
									<span className="seller-todo__content">
										<span className="seller-todo__title">{t.title}</span>
									</span>
									<span className="seller-todo__action">{t.action}</span>
								</Link>
							))}
						</div>
					)}
					{todosUnknown && (
						<div className="seller-empty seller-empty--todos flex flex-col items-center justify-center gap-1">
							<strong>{tError("todosUnavailable")}</strong>
							<span>{tError("todosUnavailableHint")}</span>
						</div>
					)}
				</section>

				<aside className="seller-card">
					<div className="seller-card__head">
						<h2>快速操作</h2>
					</div>
					<div className="seller-quickactions">
						<Link
							href="/seller-center/products/new"
							className="seller-quickaction"
						>
							<span className="seller-quickaction__icon">
								<IconPlus />
							</span>
							新增商品
						</Link>
						<Link
							href="/seller-center/coupons/new"
							className="seller-quickaction"
						>
							<span className="seller-quickaction__icon">
								<IconTicket />
							</span>
							建立優惠券
						</Link>
						<Link href="/seller-center/orders" className="seller-quickaction">
							<span className="seller-quickaction__icon">
								<IconDownload />
							</span>
							匯出訂單
						</Link>
						<Link
							href="/seller-center/posts/new"
							className="seller-quickaction"
						>
							<span className="seller-quickaction__icon">
								<IconSend />
							</span>
							發布動態
						</Link>
					</div>
				</aside>
			</div>

			<section
				className="seller-stats seller-summary-rail"
				aria-label="營運摘要"
				// biome-ignore lint/a11y/noNoninteractiveTabindex: This horizontally scrollable summary needs a keyboard focus target.
				tabIndex={0}
			>
				{stats.map((s) => (
					<StatCard
						key={s.label}
						icon={s.icon}
						value={s.value}
						label={s.label}
						change={s.change}
						changeNeutral={s.changeNeutral}
						caption={s.caption}
						note={s.noteKey ? tDashboard(s.noteKey) : undefined}
					/>
				))}
			</section>

			<section className="seller-card">
				<div className="seller-card__head">
					<h2>{tOrders("dashboard.title")}</h2>
					<Link href={SELLER_ORDERS_PENDING_HREF} className="seller-card__link">
						查看待出貨
						<AppIcon name="arrow-right" size={16} />
					</Link>
				</div>
				<PendingOrderTable
					orders={pendingShip.orders}
					loading={pendingShip.loading}
					error={pendingShip.error}
					onRetry={() => void pendingShip.retry()}
				/>
			</section>
		</div>
	);
}

function PendingOrderTable({
	orders,
	loading,
	error,
	onRetry,
}: {
	orders: SellerOrderListItem[];
	loading: boolean;
	error: Error | null;
	onRetry: () => void;
}) {
	const ut = useUiText();
	const t = useTranslations("sellerOrders");
	const defaults = useDefaultErrorText();
	if (error && orders.length === 0) {
		return (
			<div role="alert" className="flex flex-wrap items-center gap-3">
				<span className="text-sm text-danger-700">
					{errorText(error, defaults)}
				</span>
				<Button size="sm" variant="bordered" color="default" onClick={onRetry}>
					{t("retry")}
				</Button>
			</div>
		);
	}
	if (loading && orders.length === 0) {
		return (
			<div className="seller-table-wrap seller-mobile-disclosure-desktop">
				<table className="seller-table">
					<thead>
						<tr>
							<th>編號</th>
							<th>顧客</th>
							<th>商品 / 事由</th>
							<th>數量</th>
							<th>金額</th>
							<th>狀態</th>
							<th>操作</th>
						</tr>
					</thead>
					<tbody>
						<SellerTableSkeletonRows columns={7} rows={3} />
					</tbody>
				</table>
			</div>
		);
	}
	if (orders.length === 0) {
		return (
			<EmptyStatePanel
				icon="paper"
				title="目前沒有待處理項目"
				description={t("dashboard.emptyDescription")}
				className="seller-empty seller-empty--orders"
				iconSize={118}
			/>
		);
	}

	const visible = orders
		.slice(0, 5)
		.map((order) => toDisplayRow(ut, order, t("removed")));

	return (
		<>
			<div className="seller-table-wrap seller-mobile-disclosure-desktop">
				<table className="seller-table">
					<thead>
						<tr>
							<th>編號</th>
							<th>顧客</th>
							<th>商品 / 事由</th>
							<th>數量</th>
							<th>金額</th>
							<th>狀態</th>
							<th>操作</th>
						</tr>
					</thead>
					<tbody>
						{visible.map((r) => (
							<tr key={r.key}>
								<td className="seller-table__id">{r.id}</td>
								<td className="seller-table__buyer">
									<strong>{r.buyer}</strong>
									{r.buyerPhone && <small>{r.buyerPhone}</small>}
								</td>
								<td>{r.product}</td>
								<td>{r.qty || "—"}</td>
								<td className="seller-table__amount">{r.amount}</td>
								<td>
									<span className={`seller-status ${r.statusClass}`}>
										{r.statusLabel}
									</span>
								</td>
								<td>
									<Link href={r.href} className="seller-table__action">
										{r.actionLabel}
									</Link>
								</td>
							</tr>
						))}
					</tbody>
				</table>
			</div>

			<SellerMobileDisclosureList
				items={visible}
				getKey={displayRowKey}
				ariaLabel={t("dashboard.listLabel")}
				getSummary={(row) => ({
					label: `${row.statusLabel} ${row.id}`,
					leading: <SellerMobileDisclosureIcon name="bag" />,
					title: row.id,
					meta: row.amount,
					status: (
						<span className={`seller-status ${row.statusClass}`}>
							{row.statusLabel}
						</span>
					),
				})}
				renderDetails={(row) => (
					<>
						<div className="seller-mobile-disclosure__body">
							<div className="seller-mobile-disclosure__detail-row">
								<span>顧客</span>
								<strong>
									{row.buyer}
									{row.buyerPhone ? ` · ${row.buyerPhone}` : ""}
								</strong>
							</div>
							<div className="seller-mobile-disclosure__detail-row">
								<span>商品 / 事由</span>
								<strong>
									{row.product}
									{row.qty ? ` ×${row.qty}` : ""}
								</strong>
							</div>
						</div>
						<div className="seller-mobile-disclosure__actions">
							<Link href={row.href} className="seller-table__action">
								{row.actionLabel}
							</Link>
						</div>
					</>
				)}
			/>
		</>
	);
}

interface DisplayRow {
	key: string;
	id: string;
	buyer: string;
	buyerPhone?: string;
	product: string;

	qty: string;
	amount: string;
	statusLabel: string;
	statusClass: string;
	href: string;
	actionLabel: string;
}

function displayRowKey(row: DisplayRow): string {
	return row.key;
}

function toDisplayRow(
	ut: UiText,
	order: SellerOrderListItem,
	removedLabel: string,
): DisplayRow {
	const removed = order.personalDataClearedAt !== undefined;
	return {
		key: order.orderNo,
		id: order.orderNo,
		buyer: removed ? removedLabel : order.recipient?.name || "—",
		buyerPhone: removed ? undefined : order.recipient?.phone || undefined,
		product: orderProductText(order),
		qty: orderQuantityText(ut, order.lines),
		amount: formatOrderMoney(order.payableAmount),
		statusLabel: orderStatusText(ut, order.status),
		statusClass: "seller-status--pending",
		href: `${SELLER_ORDERS_PENDING_HREF}&focus=${encodeURIComponent(order.orderNo)}`,
		actionLabel: "處理出貨",
	};
}

function formatToday(): string {
	const parts = taipeiParts(Date.now());
	if (!parts) return "";
	const pad = (n: number) => String(n).padStart(2, "0");
	const weekdays = ["日", "一", "二", "三", "四", "五", "六"];
	return `${parts.year}-${pad(parts.month)}-${pad(parts.day)} 週${weekdays[parts.weekday]}`;
}

export function todosPhaseOf(
	dash: SellerDashboard | null,
	loadFailed: boolean,
): "loading" | "unknown" | "ready" {
	if (dash === null && !loadFailed) return "loading";
	return dash?.orderStatusCounts ? "ready" : "unknown";
}

interface TodoItem {
	id: string;
	title: string;
	action: string;
	href: string;
	urgent: boolean;
}

function buildTodos(dash: SellerDashboard | null): TodoItem[] {
	const counts = dash?.orderStatusCounts;
	if (!counts) return [];
	const out: TodoItem[] = [];
	if (counts.pendingShipmentCount > 0) {
		out.push({
			id: "ship",
			title: `${counts.pendingShipmentCount} 筆訂單待出貨`,
			action: "處理",
			href: SELLER_ORDERS_PENDING_HREF,
			urgent: true,
		});
	}
	if (counts.inProgressCount > 0) {
		out.push({
			id: "shipping",
			title: `${counts.inProgressCount} 筆訂單運送中`,
			action: "追蹤",
			href: SELLER_ORDERS_IN_TRANSIT_HREF,
			urgent: false,
		});
	}
	return out;
}

interface StatItem {
	label: string;
	value: string;
	change: string;
	changeNeutral?: boolean;

	caption?: string;
	noteKey?: "productViewsNote";
	icon: React.ReactNode;
}

const UNSET_TEXT = "—";

export function buildStats(dash: SellerDashboard | null): StatItem[] {
	const revenue = dash?.sales?.revenue;
	const counts = dash?.orderStatusCounts;
	const views = dash?.productViews;
	const newFollowers = dash?.followers?.newFollowers;
	const period = periodLabel(dash?.currentPeriod);

	const revenueChange = formatGrowth(periodGrowthPercent(revenue));
	const viewsChange = formatGrowth(periodGrowthPercent(views));

	return [
		{
			label: "近 7 日營收",
			value: revenue
				? `NT$ ${Number(revenue.current).toLocaleString()}`
				: UNSET_TEXT,
			change: revenueChange.text,
			changeNeutral: revenueChange.neutral,
			caption: period,
			icon: <IconDollar />,
		},
		{
			label: "待出貨訂單",
			value: counts ? String(counts.pendingShipmentCount) : UNSET_TEXT,
			change:
				counts && counts.aftersalesCount > 0
					? `${counts.aftersalesCount} 筆售後`
					: UNSET_TEXT,
			changeNeutral: !counts || counts.aftersalesCount === 0,
			icon: <IconBox />,
		},
		{
			label: "商品瀏覽",
			value: views ? views.current.toLocaleString() : UNSET_TEXT,
			change: viewsChange.text,
			changeNeutral: viewsChange.neutral,
			caption: period,
			noteKey: "productViewsNote",
			icon: <IconEye />,
		},
		{
			label: "新追蹤者",
			value: newFollowers
				? newFollowers.current > 0
					? `+${newFollowers.current}`
					: "0"
				: UNSET_TEXT,
			change: newFollowers ? "近 7 日" : UNSET_TEXT,
			changeNeutral: true,
			caption: period,
			icon: <IconUsers />,
		},
	];
}

export function formatGrowth(percent: number | undefined): {
	text: string;
	neutral: boolean;
} {
	if (percent === undefined) return { text: UNSET_TEXT, neutral: true };
	const sign = percent > 0 ? "+" : "";
	return { text: `較前 7 日 ${sign}${percent}%`, neutral: percent === 0 };
}

function IconPlus() {
	return <AppIcon name="plus" />;
}
function IconTicket() {
	return <AppIcon name="ticket" />;
}
function IconDownload() {
	return <AppIcon name="download" />;
}
function IconSend() {
	return <AppIcon name="send" />;
}
function IconDollar() {
	return <AppIcon name="wallet" />;
}
function IconBox() {
	return <AppIcon name="box" />;
}
function IconEye() {
	return <AppIcon name="show" />;
}
function IconUsers() {
	return <AppIcon name="people" />;
}
