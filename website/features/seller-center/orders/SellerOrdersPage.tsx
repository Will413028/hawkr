"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { errorText } from "@hawkr/api/connect/errors";
import {
	OrderStatus,
	type SellerOrderListItem,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	orderingAfterSaleSellerTab,
	orderingSellerOrderShipAction,
} from "@hawkr/ui-text/keys";
import { useTranslations } from "next-intl";
import {
	debounce,
	parseAsString,
	parseAsStringEnum,
	useQueryState,
} from "nuqs";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import Link from "@/components/shared/Link";
import { ScrollableTableRegion } from "@/components/shared/ScrollableTableRegion";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { TruckSpinner } from "@/components/shared/TruckSpinner";
import Button from "@/components/ui/Button";
import { orderAfterSaleBadge } from "@/features/after-sales/presentation";
import {
	formatOrderMoney,
	formatOrderTime,
	orderStatusText,
} from "@/features/orders/components/orderPresentation";
import { downloadCsv } from "@/lib/csv/export";
import { formatTaipeiMonthDayTime } from "@/lib/date/taipei";
import { useSellerAfterSaleList } from "@/lib/hooks/useAfterSales";
import {
	useFetchAllSellerOrders,
	useSellerOrderCounts,
	useSellerOrderList,
	useShipCapability,
} from "@/lib/hooks/useSellerOrders";
import { useSellerWorkspaceRealtimeStatus } from "@/lib/hooks/useSellerWorkspaceRealtime";
import {
	type UiText,
	useDefaultErrorText,
	useUiText,
} from "@/lib/i18n/ui-text";
import { imageUri } from "@/lib/media/image";
import { minorNumber } from "@/lib/money/minor-units";
import { LOCATION_CHANGE_EVENT } from "@/lib/navigation/location-change";
import { formatNullableCount } from "@/lib/seller/order-dashboard-counts";
import { useSellerDataScope } from "@/lib/seller-data/scope";
import { useChatDrawerStore } from "@/lib/state/chat-drawer-store";
import { SellerEmptyState } from "../components/SellerEmptyState";
import { SellerOrdersSkeletonRows } from "../components/SellerPageSkeletons";
import { SummaryStatCard } from "../components/SummaryStatCard";
import { AfterSalesTabBody } from "./AfterSalesTabBody";
import {
	closedOrderDrawerState,
	effectiveDetailOrderNo,
	focusOrderNoFromSearch,
	type OrderDrawerState,
} from "./orderDrawerState";
import {
	SELLER_ORDER_TAB_KEYS,
	SELLER_ORDER_TAB_STATUSES,
	type SellerOrderTabKey,
} from "./orderTabs";
import { RealtimeSyncNotice } from "./RealtimeSyncNotice";
import SellerOrderDetailDrawer from "./SellerOrderDetailDrawer";
import ShipOrderDialog from "./ShipOrderDialog";
import {
	orderProductText,
	orderQuantityText,
	sellerOrderStatusClass,
} from "./sellerOrderPresentation";

const KEYWORD_DELAY_MS = 250;
const tabQueryParser = parseAsStringEnum<SellerOrderTabKey>([
	...SELLER_ORDER_TAB_KEYS,
])
	.withOptions({ history: "replace", shallow: true, scroll: false })
	.withDefault("pending");
const orderSearchQueryParser = parseAsString
	.withOptions({
		history: "replace",
		shallow: true,
		scroll: false,
		limitUrlUpdates: debounce(KEYWORD_DELAY_MS),
	})
	.withDefault("");

function tabFromSearch(search: string): SellerOrderTabKey {
	const tab = new URLSearchParams(search).get("tab");
	return SELLER_ORDER_TAB_KEYS.find((key) => key === tab) ?? "pending";
}

function useDebouncedKeyword(value: string): string {
	const [keyword, setKeyword] = React.useState(value);
	React.useEffect(() => {
		const timer = window.setTimeout(() => setKeyword(value), KEYWORD_DELAY_MS);
		return () => window.clearTimeout(timer);
	}, [value]);
	return keyword.trim();
}

export default function SellerOrdersPage() {
	const t = useTranslations("sellerOrders");
	const ut = useUiText();
	const defaults = useDefaultErrorText();
	const [urlActiveTab, setTabParam] = useQueryState("tab", tabQueryParser);
	const [search, setSearchParam] = useQueryState("q", orderSearchQueryParser);
	const [focusOrderNo, setFocusOrderNoParam] = useQueryState(
		"focus",
		parseAsString,
	);
	const [activeTab, setActiveTabState] = React.useState(urlActiveTab);
	const [drawerState, setDrawerState] = React.useState<OrderDrawerState>(() =>
		closedOrderDrawerState(null),
	);
	const [shippingOrderNo, setShippingOrderNo] = React.useState<string | null>(
		null,
	);
	const tabRef = React.useRef(activeTab);
	tabRef.current = activeTab;
	React.useEffect(() => {
		const syncFromLocation = () => {
			const next = tabFromSearch(window.location.search);
			if (next === tabRef.current) return;
			setActiveTabState(next);
			setDrawerState(
				closedOrderDrawerState(focusOrderNoFromSearch(window.location.search)),
			);
		};
		window.addEventListener("popstate", syncFromLocation);
		window.addEventListener(LOCATION_CHANGE_EVENT, syncFromLocation);
		return () => {
			window.removeEventListener("popstate", syncFromLocation);
			window.removeEventListener(LOCATION_CHANGE_EVENT, syncFromLocation);
		};
	}, []);

	const keyword = useDebouncedKeyword(search);
	const scope = useSellerDataScope();
	const handlesAfterSales = scope.hasCapability("orders.after_sales");
	const afterSalesTab = activeTab === "after_sales" && handlesAfterSales;
	const listTab = activeTab === "after_sales" ? "pending" : activeTab;
	const filter = {
		statuses: SELLER_ORDER_TAB_STATUSES[listTab],
		keyword,
	};
	const list = useSellerOrderList(filter, { enabled: !afterSalesTab });
	const afterSales = useSellerAfterSaleList(afterSalesTab);
	const counts = useSellerOrderCounts();
	const fetchAll = useFetchAllSellerOrders();
	const realtimeStatus = useSellerWorkspaceRealtimeStatus();
	const canExport = scope.hasCapability("orders.export");
	const canViewRecipient = scope.hasCapability("orders.view_recipient");

	const total = counts.counts
		? counts.counts.pending + counts.counts.in_transit + counts.counts.completed
		: null;

	const queryFocusOrderNo = focusOrderNo?.trim() || null;
	// biome-ignore lint/correctness/useExhaustiveDependencies: queryFocusOrderNo is the reset signal for the local URL-focus dismissal guard.
	React.useEffect(() => {
		setDrawerState((current) => ({
			...current,
			dismissedFocusOrderNo: null,
		}));
	}, [queryFocusOrderNo]);
	const openDetailOrderNo = effectiveDetailOrderNo(
		drawerState,
		queryFocusOrderNo,
	);
	const openDetail = React.useCallback((orderNo: string | null) => {
		setDrawerState((current) => ({ ...current, detailOrderNo: orderNo }));
	}, []);

	const setActiveTab = (tab: SellerOrderTabKey) => {
		if (tab === activeTab) return;
		setDrawerState(closedOrderDrawerState(queryFocusOrderNo));
		setActiveTabState(tab);
		void setTabParam(tab);
	};

	const [exporting, setExporting] = React.useState(false);
	const [exportError, setExportError] = React.useState<unknown>(null);
	const exportCsv = async () => {
		setExporting(true);
		setExportError(null);
		try {
			const orders = await fetchAll(filter);
			downloadCsv(`orders-${new Date().toISOString().slice(0, 10)}.csv`, [
				[
					t("columns.orderNo"),
					t("columns.placedAt"),
					t("columns.customer"),
					t("columns.phone"),
					t("columns.product"),
					t("columns.quantity"),
					t("columns.amount"),
					t("columns.status"),
				],
				...orders.map((order) => [
					order.orderNo,
					formatOrderTime(order.placedAt),
					order.personalDataClearedAt
						? t("removed")
						: (order.recipient?.name ?? ""),
					order.personalDataClearedAt
						? t("removed")
						: (order.recipient?.phone ?? ""),
					orderProductText(order),
					orderQuantityText(ut, order.lines),
					String(minorNumber(order.payableAmount)),
					orderStatusText(ut, order.status),
				]),
			]);
		} catch (err) {
			setExportError(err);
		} finally {
			setExporting(false);
		}
	};
	const [refreshingAll, setRefreshingAll] = React.useState(false);
	const refresh = async () => {
		setRefreshingAll(true);
		try {
			await Promise.allSettled([
				afterSalesTab ? afterSales.refresh() : list.refresh(),
				counts.refresh(),
			]);
		} finally {
			setRefreshingAll(false);
		}
	};
	const headerBusy = list.loading || list.refreshing || refreshingAll;

	const tabs: ReadonlyArray<{
		key: SellerOrderTabKey;
		label: string;
		tint: "accent" | "info" | "primary";
		icon: "box" | "truck" | "check" | "paper";
	}> = [
		{
			key: "pending",
			label: orderStatusText(ut, OrderStatus.PAID),
			tint: "accent",
			icon: "box",
		},
		{
			key: "in_transit",
			label: orderStatusText(ut, OrderStatus.SHIPPED),
			tint: "info",
			icon: "truck",
		},
		{
			key: "completed",
			label: t("closedTab"),
			tint: "primary",
			icon: "check",
		},
		...(handlesAfterSales
			? [
					{
						key: "after_sales" as const,
						label: ut(orderingAfterSaleSellerTab()),
						tint: "accent" as const,
						icon: "paper" as const,
					},
				]
			: []),
	];

	return (
		<SellerPageShell
			className="seller-orders"
			title={t("title")}
			actionsClassName="seller-orders__header-actions"
			subtitle={
				total == null
					? t("totalLoading")
					: t("total", { count: total.toLocaleString() })
			}
			actions={
				<>
					<div className="seller-orders__search" hidden={afterSalesTab}>
						<AppIcon name="search" />
						<input
							type="search"
							value={search}
							maxLength={100}
							onChange={(e) => void setSearchParam(e.target.value)}
							placeholder={t(
								canViewRecipient
									? "searchPlaceholder"
									: "searchPlaceholderMasked",
							)}
							aria-label={t("searchLabel")}
						/>
					</div>
					<Button
						type="button"
						variant="bordered"
						color="default"
						size="sm"
						className="seller-orders__btn"
						onClick={() => void refresh()}
						disabled={headerBusy}
						isLoading={headerBusy}
						loadingLabel={t("refreshing")}
					>
						<AppIcon name="refresh" size={14} />
						{t("refresh")}
					</Button>
					{canExport && !afterSalesTab ? (
						<button
							type="button"
							className="seller-orders__btn seller-orders__btn--primary"
							onClick={() => void exportCsv()}
							disabled={exporting || list.orders.length === 0}
						>
							<AppIcon name="download" />
							{exporting ? t("exporting") : t("export")}
						</button>
					) : null}
				</>
			}
		>
			<div
				className="seller-inventory__stats seller-orders__status-tabs"
				role="tablist"
				aria-label={t("tabsLabel")}
			>
				{tabs.map((tab) => (
					<SummaryStatCard
						key={tab.key}
						label={tab.label}
						value={formatNullableCount(counts.counts?.[tab.key] ?? null)}
						tint={tab.tint}
						icon={<AppIcon name={tab.icon} />}
						active={activeTab === tab.key}
						onClick={() => setActiveTab(tab.key)}
					/>
				))}
			</div>

			<RealtimeSyncNotice status={realtimeStatus} />

			{exportError ? (
				<p className="m-0 text-sm text-danger-700" role="alert">
					{errorText(exportError, defaults)}
				</p>
			) : null}

			{list.error && !afterSalesTab ? (
				<div role="alert" className="flex flex-wrap items-center gap-3">
					<span className="text-sm text-danger-700">
						{errorText(list.error, defaults)}
					</span>
					<Button
						size="sm"
						variant="bordered"
						color="default"
						onClick={() => void list.retry()}
					>
						{t("retry")}
					</Button>
				</div>
			) : null}

			{afterSalesTab ? (
				<AfterSalesTabBody list={afterSales} openDetail={openDetail} />
			) : list.error && list.orders.length === 0 ? null : (
				<OrdersTabBody
					loading={list.loading}
					loadingMore={list.loadingMore}
					orders={list.orders}
					keyword={keyword}
					openDetail={openDetail}
					openShip={setShippingOrderNo}
					hasMore={list.hasMore}
					loadMore={list.loadMore}
				/>
			)}

			{shippingOrderNo ? (
				<ShipOrderDialog
					orderNo={shippingOrderNo}
					onClose={() => setShippingOrderNo(null)}
				/>
			) : null}

			<SellerOrderDetailDrawer
				open={openDetailOrderNo !== null}
				orderNo={openDetailOrderNo}
				onMutated={refresh}
				onClose={() => {
					openDetail(null);
					if (queryFocusOrderNo) {
						setDrawerState((current) => ({
							...current,
							dismissedFocusOrderNo: queryFocusOrderNo,
						}));
						void setFocusOrderNoParam(null);
					}
				}}
			/>
		</SellerPageShell>
	);
}

interface OrdersTabBodyProps {
	loading: boolean;
	loadingMore: boolean;
	orders: ReadonlyArray<SellerOrderListItem>;
	keyword: string;
	openDetail: (orderNo: string) => void;
	openShip: (orderNo: string) => void;
	hasMore: boolean;
	loadMore: () => void | Promise<void>;
}

function OrdersTabBody({
	loading,
	loadingMore,
	orders,
	keyword,
	openDetail,
	openShip,
	hasMore,
	loadMore,
}: OrdersTabBodyProps) {
	const t = useTranslations("sellerOrders");
	const [expandedMobileOrderNo, setExpandedMobileOrderNo] = React.useState<
		string | null
	>(null);
	React.useEffect(() => {
		setExpandedMobileOrderNo((current) =>
			current && !orders.some((order) => order.orderNo === current)
				? null
				: current,
		);
	}, [orders]);

	const empty = (
		<SellerEmptyState
			variant="orders"
			searchQuery={keyword}
			title={keyword ? t("noMatch") : undefined}
			seamless
		/>
	);
	const more = hasMore ? (
		<Button
			variant="bordered"
			color="default"
			size="sm"
			onClick={() => void loadMore()}
			isLoading={loadingMore}
			loadingLabel={t("loadingMore")}
		>
			{t("loadMore")}
		</Button>
	) : null;

	return (
		<>
			<div className="seller-orders__card seller-orders__desktop-view">
				<ScrollableTableRegion label={t("tableLabel")}>
					<table className="seller-orders__table seller-orders__table--orders">
						<thead>
							<tr>
								<th>{t("columns.orderNo")}</th>
								<th>{t("columns.customer")}</th>
								<th>{t("columns.product")}</th>
								<th className="is-center">{t("columns.quantity")}</th>
								<th className="is-right">{t("columns.amount")}</th>
								<th className="is-center">{t("columns.status")}</th>
								<th className="is-center">{t("columns.actions")}</th>
							</tr>
						</thead>
						<tbody>
							{loading ? (
								<SellerOrdersSkeletonRows rows={6} />
							) : orders.length === 0 ? (
								<tr>
									<td colSpan={7} className="seller-orders__empty">
										{empty}
									</td>
								</tr>
							) : (
								orders.map((order) => (
									<OrderRow
										key={order.orderNo}
										order={order}
										onOpenDetail={() => openDetail(order.orderNo)}
										onShip={() => openShip(order.orderNo)}
									/>
								))
							)}
						</tbody>
					</table>
				</ScrollableTableRegion>
				{more && <div className="seller-orders__more">{more}</div>}
			</div>

			<section
				className="seller-orders__mobile-view"
				aria-label={t("listLabel")}
			>
				{loading ? (
					<div className="seller-orders__mobile-loading" role="status">
						<TruckSpinner size={24} label={t("loading")} />
						<span>{t("loading")}</span>
					</div>
				) : orders.length === 0 ? (
					<div className="seller-orders__mobile-empty">{empty}</div>
				) : (
					<ul className="seller-orders__mobile-list">
						{orders.map((order) => (
							<li key={order.orderNo}>
								<MobileOrderCard
									order={order}
									expanded={expandedMobileOrderNo === order.orderNo}
									onToggleExpanded={() =>
										setExpandedMobileOrderNo((current) =>
											current === order.orderNo ? null : order.orderNo,
										)
									}
									onOpenDetail={() => openDetail(order.orderNo)}
									onShip={() => openShip(order.orderNo)}
								/>
							</li>
						))}
					</ul>
				)}

				{more && (
					<div className="seller-orders__more seller-orders__mobile-more">
						{more}
					</div>
				)}
			</section>
		</>
	);
}

interface OrderRowProps {
	order: SellerOrderListItem;
	onOpenDetail: () => void;
	onShip: () => void;
}

interface MobileOrderCardProps extends OrderRowProps {
	expanded: boolean;
	onToggleExpanded: () => void;
}

function buyerName(order: SellerOrderListItem, deletedLabel: string): string {
	if (order.buyer?.deleted) return deletedLabel;
	return order.buyer?.displayName.trim() || "—";
}

function statusLabel(
	ut: UiText,
	order: SellerOrderListItem,
	deadline: (time: string) => string,
): string {
	const status = orderStatusText(ut, order.status);
	if (order.status !== OrderStatus.PAID || !order.handlingDueAt) return status;
	const due = formatTaipeiMonthDayTime(timestampDate(order.handlingDueAt));
	return `${status}·${deadline(due)}`;
}

function OrderStatusSummary({
	order,
	className,
}: {
	order: SellerOrderListItem;
	className?: string;
}) {
	const t = useTranslations("sellerOrders");
	const ut = useUiText();
	const badge = orderAfterSaleBadge(ut, {
		role: "seller",
		entry: order.afterSale,
		refunds: order.refunds,
		payable: order.payableAmount,
		now: Date.now(),
	});
	return (
		<span
			className={["seller-orders__status-stack", className]
				.filter(Boolean)
				.join(" ")}
		>
			<span
				className={`seller-orders__status ${sellerOrderStatusClass(order.status)}`}
			>
				{statusLabel(ut, order, (time) => t("deadlineSuffix", { time }))}
			</span>
			{badge ? (
				<span
					className={`seller-orders__status ${sellerOrderStatusClass(badge.tone)}`}
				>
					{badge.text}
				</span>
			) : null}
		</span>
	);
}

function ShipButton({
	order,
	className,
	onShip,
}: {
	order: SellerOrderListItem;
	className: string;
	onShip: () => void;
}) {
	const ut = useUiText();
	const { canShip, suspended } = useShipCapability();
	if (order.status !== OrderStatus.PAID || !canShip) return null;
	return (
		<button
			type="button"
			className={className}
			disabled={suspended}
			onClick={(event) => {
				event.stopPropagation();
				onShip();
			}}
		>
			{ut(orderingSellerOrderShipAction())}
		</button>
	);
}

function Thumb({ order, size }: { order: SellerOrderListItem; size: number }) {
	const image = imageUri(order.lines[0]?.image, "thumb");
	return image ? (
		<AppImage
			src={image}
			alt=""
			width={size}
			height={size}
			sizes={`${size}px`}
			preset="thumb"
		/>
	) : (
		<AppIcon name="image" size={24} />
	);
}

function MobileOrderCard({
	order,
	expanded,
	onToggleExpanded,
	onOpenDetail,
	onShip,
}: MobileOrderCardProps) {
	const t = useTranslations("sellerOrders");
	const ut = useUiText();
	const headingId = React.useId();
	const detailsId = React.useId();

	return (
		<article
			className={[
				"seller-orders__mobile-card",
				expanded ? "seller-orders__mobile-card--expanded" : "",
			]
				.filter(Boolean)
				.join(" ")}
			aria-labelledby={headingId}
		>
			<button
				type="button"
				className="seller-orders__mobile-card-toggle"
				onClick={onToggleExpanded}
				aria-expanded={expanded}
				aria-controls={detailsId}
			>
				<strong id={headingId} className="seller-orders__mobile-card-order">
					{order.orderNo}
				</strong>
				<OrderStatusSummary
					order={order}
					className="seller-orders__mobile-card-status seller-orders__mobile-card-status--compact"
				/>
				<span className="seller-orders__mobile-card-chevron" aria-hidden="true">
					<AppIcon name="chevron-down" size={18} />
				</span>
				<span className="visually-hidden">
					{expanded ? t("collapse") : t("expand")}
				</span>
			</button>

			<div
				id={detailsId}
				className="seller-orders__mobile-card-details"
				hidden={!expanded}
			>
				<button
					type="button"
					className="seller-orders__mobile-card-main"
					onClick={onOpenDetail}
				>
					<span className="visually-hidden">{t("view")}</span>
					<span className="seller-orders__mobile-card-meta">
						<small className="seller-orders__mobile-card-time">
							{formatOrderTime(order.placedAt)}
						</small>
					</span>

					<span className="seller-orders__mobile-card-summary">
						<strong className="seller-orders__mobile-card-buyer">
							{buyerName(order, t("deletedBuyer"))}
						</strong>
						<strong className="seller-orders__mobile-card-amount">
							{formatOrderMoney(order.payableAmount)}
						</strong>
					</span>

					<span className="seller-orders__mobile-card-product">
						<span
							className="seller-orders__mobile-card-thumb"
							aria-hidden="true"
						>
							<Thumb order={order} size={44} />
						</span>
						<span className="seller-orders__mobile-card-product-text">
							<strong>{orderProductText(order)}</strong>
							<small>
								{t("totalQuantity", {
									count: orderQuantityText(ut, order.lines),
								})}
							</small>
						</span>
					</span>
				</button>

				<div className="seller-orders__mobile-card-actions">
					<ShipButton
						order={order}
						className="seller-orders__mobile-card-detail"
						onShip={onShip}
					/>
					<button
						type="button"
						className="seller-orders__mobile-card-detail"
						onClick={onOpenDetail}
					>
						{t("view")}
					</button>
					<OrderActionsMenu order={order} onOpenDetail={onOpenDetail} />
				</div>
			</div>
		</article>
	);
}

function OrderRow({ order, onOpenDetail, onShip }: OrderRowProps) {
	const t = useTranslations("sellerOrders");
	const ut = useUiText();
	const name = buyerName(order, t("deletedBuyer"));
	const buyerId = order.buyer?.buyerId;
	const linksBuyer = useSellerDataScope().hasCapability("orders.buyer_link");

	return (
		<tr
			className="seller-orders__row seller-orders__row--clickable"
			onClick={onOpenDetail}
		>
			<td>
				<button
					type="button"
					className="seller-orders__open-btn"
					onClick={(e) => {
						e.stopPropagation();
						onOpenDetail();
					}}
				>
					<span>
						<strong className="seller-orders__order-no">{order.orderNo}</strong>
						<small>{formatOrderTime(order.placedAt)}</small>
					</span>
				</button>
			</td>
			<td>
				<div className="seller-orders__buyer">
					<span className="seller-orders__buyer-avatar" aria-hidden="true">
						<span className="seller-orders__buyer-initial">
							{name.charAt(0)}
						</span>
					</span>
					<span className="seller-orders__buyer-text">
						{buyerId && linksBuyer ? (
							<Link
								href={`/seller-center/customers/${encodeURIComponent(buyerId)}`}
								className="seller-orders__buyer-link"
								onClick={(event) => event.stopPropagation()}
							>
								<strong>{name}</strong>
							</Link>
						) : (
							<strong>{name}</strong>
						)}
					</span>
				</div>
			</td>
			<td className="seller-orders__product">
				<div className="seller-orders__product-cell">
					<span className="seller-orders__product-thumb" aria-hidden="true">
						<Thumb order={order} size={40} />
					</span>
					<span className="seller-orders__product-text">
						<strong>{orderProductText(order)}</strong>
						{order.lines.length > 1 && (
							<small>{t("moreLines", { count: order.lines.length })}</small>
						)}
					</span>
				</div>
			</td>
			<td className="is-center">{orderQuantityText(ut, order.lines)}</td>
			<td className="is-right seller-orders__amount">
				{formatOrderMoney(order.payableAmount)}
			</td>
			<td className="is-center">
				<OrderStatusSummary order={order} />
			</td>
			<td className="is-center">
				<div className="seller-orders__actions">
					<ShipButton
						order={order}
						className="seller-orders__action"
						onShip={onShip}
					/>
					<button
						type="button"
						className="seller-orders__action seller-orders__action--secondary"
						onClick={(e) => {
							e.stopPropagation();
							onOpenDetail();
						}}
					>
						{t("view")}
					</button>
					<OrderActionsMenu order={order} onOpenDetail={onOpenDetail} />
				</div>
			</td>
		</tr>
	);
}

function OrderActionsMenu({
	order,
	onOpenDetail,
}: {
	order: SellerOrderListItem;
	onOpenDetail: () => void;
}) {
	const t = useTranslations("sellerOrders");
	const [open, setOpen] = React.useState(false);
	const rootRef = React.useRef<HTMLDivElement>(null);
	const openChat = useChatDrawerStore((state) => state.openChat);
	const canMessage = useSellerDataScope().hasCapability("orders.message_buyer");

	React.useEffect(() => {
		if (!open) return;
		const onDown = (e: MouseEvent) => {
			if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
		};
		const onKey = (e: KeyboardEvent) => {
			if (e.key === "Escape") setOpen(false);
		};
		document.addEventListener("mousedown", onDown);
		document.addEventListener("keydown", onKey);
		return () => {
			document.removeEventListener("mousedown", onDown);
			document.removeEventListener("keydown", onKey);
		};
	}, [open]);

	const buyer = order.buyer;
	const buyerId = buyer && !buyer.deleted ? buyer.buyerId : "";

	return (
		<div className="seller-orders__menu" ref={rootRef}>
			<button
				type="button"
				className="seller-orders__action-icon"
				aria-label={t("more")}
				aria-haspopup="menu"
				aria-expanded={open}
				onClick={(e) => {
					e.stopPropagation();
					setOpen((v) => !v);
				}}
			>
				<AppIcon name="more" />
			</button>
			{open && (
				<div
					className="seller-orders__menu-list"
					role="menu"
					onClick={(e) => e.stopPropagation()}
					onKeyDown={(e) => e.stopPropagation()}
				>
					<button
						type="button"
						role="menuitem"
						onClick={() => {
							setOpen(false);
							onOpenDetail();
						}}
					>
						{t("view")}
					</button>
					{canMessage && buyerId && order.paidAt && (
						<button
							type="button"
							role="menuitem"
							onClick={() => {
								setOpen(false);
								openChat(buyerId, { name: buyer?.displayName });
							}}
						>
							{t("contact")}
						</button>
					)}
				</div>
			)}
		</div>
	);
}
