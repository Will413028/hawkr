"use client";

/**
 * 賣家訂單列表。`/app/orders?view=seller` 已由 gateway 依 JWT session 圈定範圍，
 * 前端**不要**再做 client-side re-scoping（賣家 App 端同樣沒做，行為一致）。
 *
 * 曾有一道 guard 拿訂單的 `storeId` 去比對賣家自身記錄的 `account_id`——那是兩個
 * 不同的 id 空間（見設計書 44 買賣家身分分離），結果每一列合法資料都被濾掉：訂單
 * 列表、儀表板「待出貨」區塊、訂單詳情頁全空白，統計卡卻因直接讀同一份回應的
 * `total` 而顯示真實數字。真要再加，先確認比對的是同一個 id 空間。
 */

import { useSearchParams } from "next/navigation";
import {
	debounce,
	parseAsString,
	parseAsStringEnum,
	useQueryState,
	useQueryStates,
} from "nuqs";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";
import AppImage from "@/components/shared/AppImage";
import Link from "@/components/shared/Link";
import { ScrollableTableRegion } from "@/components/shared/ScrollableTableRegion";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { TruckSpinner } from "@/components/shared/TruckSpinner";
import Button from "@/components/ui/Button";
import {
	REFUND_REASON_LABEL,
	type RefundReasonValue,
} from "@/lib/codemeta/enums";
import { downloadCsv } from "@/lib/csv/export";
import { formatTaipeiDateTime } from "@/lib/date/taipei";
import { useAllSellerOrders } from "@/lib/hooks/useOrders";
import { useSellerAfterSales } from "@/lib/hooks/useSellerAfterSales";
import { useSellerCustomerLookup } from "@/lib/hooks/useSellerCustomerLookup";
import { useSellerDashboard } from "@/lib/hooks/useSellerDashboard";
import { useSellerWorkspaceRealtimeStatus } from "@/lib/hooks/useSellerWorkspaceRealtime";
import { LOCATION_CHANGE_EVENT } from "@/lib/navigation/location-change";
import type { Order } from "@/lib/orders/types";
import { STATUS_LABEL } from "@/lib/orders/types";
import {
	AFTER_SALE_STATUS_LABEL,
	type AfterSaleCase,
	type AfterSaleGroup,
	afterSaleGroupOf,
	afterSaleIsTerminal,
} from "@/lib/seller/after-sales";
import {
	formatNullableCount,
	type SellerOrderTabCounts,
} from "@/lib/seller/order-dashboard-counts";
import { useChatDrawerStore } from "@/lib/state/chat-drawer-store";
import { SellerEmptyState } from "../components/SellerEmptyState";
import { SellerOrdersSkeletonRows } from "../components/SellerPageSkeletons";
import { SummaryStatCard } from "../components/SummaryStatCard";
import { AfterSalePanel } from "./AfterSalePanel";
import CancelOrderDialog from "./CancelOrderDialog";
import { formatDeadline } from "./orderDisplay";
import {
	closedOrderDrawerState,
	effectiveDetailOrderNo,
	focusOrderNoFromSearch,
	type OrderDrawerState,
} from "./orderDrawerState";
import {
	SELLER_ORDER_TAB_LABEL,
	type SellerOrderTabKey,
	sellerOrderTabFor,
} from "./orderTabs";
import { RealtimeSyncNotice } from "./RealtimeSyncNotice";
import SellerOrderDetailDrawer from "./SellerOrderDetailDrawer";

type TabKey = SellerOrderTabKey;
const TAB_KEYS: ReadonlyArray<TabKey> = [
	"pending",
	"in_transit",
	"completed",
	"aftersale",
];
/** Rows revealed per 「載入更多」 click — an in-memory window over the already
 * fully loaded order set (the whole queue is fetched up front for counts). */
const ORDER_PAGE_SIZE = 20;
const ORDER_URL_STATE_OPTIONS = {
	history: "replace",
	shallow: true,
	scroll: false,
} as const;
const tabQueryParser = parseAsStringEnum<TabKey>([...TAB_KEYS])
	.withOptions(ORDER_URL_STATE_OPTIONS)
	.withDefault("pending");
const orderSearchQueryParser = parseAsString
	.withOptions({
		...ORDER_URL_STATE_OPTIONS,
		limitUrlUpdates: debounce(250),
	})
	.withDefault("");
const legacyOrderQueryParser = parseAsString.withOptions(
	ORDER_URL_STATE_OPTIONS,
);

interface TabDef {
	key: TabKey;
	label: string;
	/** Semantic statuses owned by the tab — used only by `tabFromQuery()` to map
	 * a legacy `?status=` deep-link onto its owning tab. Live classification of
	 * loaded orders runs through `sellerOrderTabFor`, not this list. */
	statuses: ReadonlyArray<string>;
}

const TAB_DEFS: ReadonlyArray<TabDef> = [
	{
		key: "pending",
		label: SELLER_ORDER_TAB_LABEL.pending,
		statuses: ["paid", "preparing"],
	},
	{
		key: "in_transit",
		label: SELLER_ORDER_TAB_LABEL.in_transit,
		statuses: ["shipping", "waiting_pickup", "shipping_abnormal", "delivered"],
	},
	{
		key: "completed",
		label: SELLER_ORDER_TAB_LABEL.completed,
		statuses: [
			"completed",
			"cancelled",
			"refunded",
			"partially_refunded",
			"after_sale",
		],
	},
];

function tabFromQuery(
	tab: string | null | undefined,
	status: string | null | undefined,
	view: string | null | undefined,
): TabKey {
	if (tab) {
		if (tab === "anomalies") return "in_transit";
		if (tab === "exceptions") {
			return view === "anomaly" ? "in_transit" : "aftersale";
		}
		if (TAB_KEYS.includes(tab as TabKey)) return tab as TabKey;
	}
	if (status) {
		if (status === "after_sale") return "aftersale";
		for (const def of TAB_DEFS) {
			if (def.statuses.includes(status)) return def.key;
		}
	}
	return "pending";
}

function isLegacyTabQuery(tab: string | null | undefined): boolean {
	if (!tab) return false;
	return tab === "anomalies" || tab === "exceptions";
}

interface OrderViewState {
	tab: TabKey;
	caseNo: string | null;
}

function orderViewStateFromSearchParams(
	params: URLSearchParams,
): OrderViewState {
	return {
		tab: tabFromQuery(
			params.get("tab"),
			params.get("status"),
			params.get("view"),
		),
		caseNo: params.get("caseNo"),
	};
}

export default function SellerOrdersPage() {
	const params = useSearchParams();
	const queryTab = params?.get("tab");
	const [queryStatus, setQueryStatusParam] = useQueryState(
		"status",
		legacyOrderQueryParser,
	);
	const [queryView, setQueryViewParam] = useQueryState(
		"view",
		legacyOrderQueryParser,
	);
	const [{ tab: urlActiveTab, caseNo: urlQueryCaseNo }, setOrderViewParams] =
		useQueryStates({
			tab: tabQueryParser,
			caseNo: legacyOrderQueryParser,
		});
	const [search, setSearchParam] = useQueryState("q", orderSearchQueryParser);
	const [focusOrderNo, setFocusOrderNoParam] = useQueryState(
		"focus",
		parseAsString,
	);
	const [orderView, setOrderView] = React.useState<OrderViewState>(() => ({
		tab: urlActiveTab,
		caseNo: urlQueryCaseNo,
	}));
	const { tab: activeTab, caseNo: queryCaseNo } = orderView;
	const [drawerState, setDrawerState] = React.useState<OrderDrawerState>(() =>
		closedOrderDrawerState(null),
	);
	const setDetailOrderNo = React.useCallback((orderNo: string | null) => {
		setDrawerState((current) => ({ ...current, detailOrderNo: orderNo }));
	}, []);
	const setDismissedFocusOrderNo = React.useCallback(
		(orderNo: string | null) => {
			setDrawerState((current) => ({
				...current,
				dismissedFocusOrderNo: orderNo,
			}));
		},
		[],
	);
	const tabRef = React.useRef(activeTab);
	tabRef.current = activeTab;
	React.useEffect(() => {
		const syncFromLocation = () => {
			const next = orderViewStateFromSearchParams(
				new URLSearchParams(window.location.search),
			);
			setOrderView((current) => {
				if (current.tab === next.tab && current.caseNo === next.caseNo) {
					return current;
				}
				return next;
			});
			if (next.tab !== tabRef.current) {
				setDrawerState(
					closedOrderDrawerState(
						focusOrderNoFromSearch(window.location.search),
					),
				);
			}
		};
		window.addEventListener("popstate", syncFromLocation);
		window.addEventListener(LOCATION_CHANGE_EVENT, syncFromLocation);
		return () => {
			window.removeEventListener("popstate", syncFromLocation);
			window.removeEventListener(LOCATION_CHANGE_EVENT, syncFromLocation);
		};
	}, []);
	const setQueryCaseNoParam = React.useCallback(
		(caseNo: string | null) => {
			setOrderView((current) => ({ ...current, caseNo }));
			return setOrderViewParams({ caseNo });
		},
		[setOrderViewParams],
	);
	const queryFocusOrderNo = focusOrderNo?.trim() || null;
	const initialCaseNo = queryCaseNo?.trim() || undefined;
	const { orders, loading, refreshing, refresh } = useAllSellerOrders({
		view: "seller",
	});
	const { data: sellerDashboard, refresh: refreshSellerDashboard } =
		useSellerDashboard();
	const scopedOrders = orders;
	const {
		records: afterSaleRecords,
		lookup: afterSaleLookup,
		loading: afterSaleLoading,
		refresh: refreshAfterSales,
	} = useSellerAfterSales();
	const realtimeStatus = useSellerWorkspaceRealtimeStatus();
	const [afterSaleGroup, setAfterSaleGroup] =
		React.useState<AfterSaleGroup>("all");
	const [afterSaleShowClosed, setAfterSaleShowClosed] = React.useState(false);
	React.useEffect(() => {
		if (!afterSaleShowClosed && afterSaleGroup === "closed") {
			setAfterSaleGroup("all");
		}
	}, [afterSaleGroup, afterSaleShowClosed]);
	const tabOrders = React.useMemo(
		() =>
			scopedOrders.filter(
				(o) =>
					sellerOrderTabFor(o, afterSaleLookup.get(o.orderNo)) === activeTab,
			),
		[scopedOrders, afterSaleLookup, activeTab],
	);

	const visible = React.useMemo(() => {
		const q = search.trim().toLowerCase();
		if (!q) return tabOrders;
		return tabOrders.filter((o) => {
			if (o.orderNo.toLowerCase().includes(q)) return true;
			const name = o.shipping?.receiverName?.toLowerCase() ?? "";
			if (name.includes(q)) return true;
			const phone = o.shipping?.receiverPhone ?? "";
			if (phone.includes(q)) return true;
			return false;
		});
	}, [tabOrders, search]);
	const [visibleLimit, setVisibleLimit] = React.useState(ORDER_PAGE_SIZE);
	const pagedVisible = React.useMemo(
		() => visible.slice(0, visibleLimit),
		[visible, visibleLimit],
	);
	const hasMore = visible.length > visibleLimit;
	const loadMore = React.useCallback(() => {
		setVisibleLimit((n) => n + ORDER_PAGE_SIZE);
	}, []);
	const afterSaleVisibleRecords = React.useMemo(() => {
		const byClosed = afterSaleShowClosed
			? afterSaleRecords
			: afterSaleRecords.filter((c) => !afterSaleIsTerminal(c));
		const byGroup =
			afterSaleGroup === "all"
				? byClosed
				: byClosed.filter((c) => afterSaleGroupOf(c) === afterSaleGroup);
		const q = search.trim().toLowerCase();
		if (!q) return byGroup;
		return byGroup.filter(
			(c) =>
				c.caseNo.toLowerCase().includes(q) ||
				c.orderNo.toLowerCase().includes(q) ||
				(c.buyerName ?? "").toLowerCase().includes(q),
		);
	}, [afterSaleGroup, afterSaleRecords, afterSaleShowClosed, search]);
	const orderStatusCounts = sellerDashboard?.orderStatusCounts;
	const displayTabCounts = React.useMemo<SellerOrderTabCounts>(
		() => ({
			pending: orderStatusCounts?.pendingShipmentCount ?? null,
			in_transit: orderStatusCounts?.inProgressCount ?? null,
			completed: orderStatusCounts?.closedCount ?? null,
			aftersale: orderStatusCounts?.aftersalesCount ?? null,
		}),
		[orderStatusCounts],
	);
	const visibleOrderTotal = orderStatusCounts
		? orderStatusCounts.pendingShipmentCount +
			orderStatusCounts.inProgressCount +
			orderStatusCounts.closedCount
		: null;

	const [workspaceRefreshing, setWorkspaceRefreshing] = React.useState(false);
	const refreshOrderWorkspacePromiseRef = React.useRef<Promise<void> | null>(
		null,
	);
	const refreshOrderWorkspace = React.useCallback(() => {
		if (refreshOrderWorkspacePromiseRef.current) {
			return refreshOrderWorkspacePromiseRef.current;
		}
		setWorkspaceRefreshing(true);
		const pending = Promise.allSettled([
			refresh(),
			refreshAfterSales(),
			refreshSellerDashboard(),
		])
			.then(() => undefined)
			.finally(() => {
				if (refreshOrderWorkspacePromiseRef.current === pending) {
					refreshOrderWorkspacePromiseRef.current = null;
					setWorkspaceRefreshing(false);
				}
			});
		refreshOrderWorkspacePromiseRef.current = pending;
		return pending;
	}, [refresh, refreshAfterSales, refreshSellerDashboard]);

	// biome-ignore lint/correctness/useExhaustiveDependencies: queryFocusOrderNo is the reset signal for the local URL-focus dismissal guard.
	React.useEffect(() => {
		setDismissedFocusOrderNo(null);
	}, [queryFocusOrderNo]);
	const openDetailOrderNo = effectiveDetailOrderNo(
		drawerState,
		queryFocusOrderNo,
	);
	const setActiveTab = React.useCallback(
		(tab: TabKey) => {
			if (tab === activeTab) return;

			setVisibleLimit(ORDER_PAGE_SIZE);
			setDrawerState(closedOrderDrawerState(queryFocusOrderNo));
			setOrderView((current) => ({
				...current,
				tab,
				caseNo: tab === "aftersale" ? current.caseNo : null,
			}));
			void setOrderViewParams({
				tab,
				...(tab === "aftersale" ? {} : { caseNo: null }),
			});
		},
		[activeTab, queryFocusOrderNo, setOrderViewParams],
	);
	React.useEffect(() => {
		if (!isLegacyTabQuery(queryTab) && !queryStatus && !queryView) return;
		const nextTab = tabFromQuery(queryTab, queryStatus, queryView);
		if (nextTab !== activeTab) setActiveTab(nextTab);
		if (queryStatus) void setQueryStatusParam(null);
		if (queryView) void setQueryViewParam(null);
	}, [
		activeTab,
		queryTab,
		queryStatus,
		queryView,
		setActiveTab,
		setQueryStatusParam,
		setQueryViewParam,
	]);
	const exportCsv = () => {
		const rows =
			activeTab === "aftersale"
				? [
						[
							"案件編號",
							"訂單編號",
							"買家",
							"原因",
							"可退金額",
							"狀態",
							"申請時間",
						],
						...afterSaleVisibleRecords.map((c) => [
							c.caseNo,
							c.orderNo,
							c.buyerName ?? "",
							REFUND_REASON_LABEL[c.reason as RefundReasonValue] ??
								c.reason ??
								"",
							String(c.refundableAmount ?? "0"),
							AFTER_SALE_STATUS_LABEL[c.status] ?? c.status,
							c.createdAt ?? "",
						]),
					]
				: [
						[
							"訂單編號",
							"下單時間",
							"顧客",
							"電話",
							"商品",
							"數量",
							"金額",
							"狀態",
						],
						...visible.map((o) => [
							o.orderNo,
							new Date(o.createdAt < 1e12 ? o.createdAt * 1000 : o.createdAt)
								.toISOString()
								.replace("T", " ")
								.slice(0, 19),
							o.shipping?.receiverName ?? "",
							o.shipping?.receiverPhone ?? "",
							o.items?.[0]?.name ?? "",
							String(
								(o.items ?? []).reduce(
									(sum, it) => sum + Number(it.quantity || 0),
									0,
								),
							),
							String(o.totalActualAmount ?? "0"),
							STATUS_LABEL[o.status] || o.status,
						]),
					];
		downloadCsv(
			`${activeTab === "aftersale" ? "after-sales" : "orders"}-${new Date().toISOString().slice(0, 10)}.csv`,
			rows,
		);
	};
	const handleRefresh = refreshOrderWorkspace;

	const isAfterSaleTab = activeTab === "aftersale";
	const headerInitialLoading = isAfterSaleTab ? afterSaleLoading : loading;
	const headerBusy = headerInitialLoading || refreshing || workspaceRefreshing;
	const exportDisabled = isAfterSaleTab
		? afterSaleVisibleRecords.length === 0
		: visible.length === 0;

	return (
		<SellerPageShell
			className="seller-orders"
			title="訂單管理"
			actionsClassName={
				isAfterSaleTab ? undefined : "seller-orders__header-actions"
			}
			subtitle={
				isAfterSaleTab
					? "買家的退換貨申請，待處理的請優先回應。"
					: visibleOrderTotal == null
						? "訂單彙總載入中"
						: `共 ${visibleOrderTotal.toLocaleString()} 筆訂單`
			}
			actions={
				<>
					{isAfterSaleTab ? (
						<label className="seller-orders__toggle">
							<input
								type="checkbox"
								checked={afterSaleShowClosed}
								onChange={(e) => setAfterSaleShowClosed(e.target.checked)}
							/>
							<span>顯示已結案</span>
						</label>
					) : null}
					<div className="seller-orders__search">
						<IconSearch />
						<input
							type="search"
							value={search}
							onChange={(e) => {
								setVisibleLimit(ORDER_PAGE_SIZE);
								void setSearchParam(e.target.value);
							}}
							placeholder={
								isAfterSaleTab
									? "搜尋案件 / 訂單 / 買家…"
									: "搜尋訂單編號或顧客…"
							}
							aria-label={isAfterSaleTab ? "搜尋售後案件" : "搜尋訂單"}
						/>
					</div>
					<Button
						type="button"
						variant="bordered"
						color="default"
						size="sm"
						className="seller-orders__btn"
						onClick={() => void handleRefresh()}
						disabled={headerBusy}
						isLoading={headerBusy}
						loadingLabel={
							isAfterSaleTab ? "重新整理售後案件中…" : "重新整理訂單中…"
						}
					>
						<AppIcon name="refresh" size={14} />
						重新整理
					</Button>
					<button
						type="button"
						className="seller-orders__btn seller-orders__btn--primary"
						onClick={exportCsv}
						disabled={exportDisabled}
					>
						<IconDownload />
						匯出
					</button>
				</>
			}
		>
			<div
				className="seller-inventory__stats seller-orders__status-tabs"
				role="tablist"
				aria-label="訂單篩選"
			>
				<SummaryStatCard
					label={SELLER_ORDER_TAB_LABEL.pending}
					value={formatNullableCount(displayTabCounts.pending)}
					tint="accent"
					icon={<IconPackage />}
					active={activeTab === "pending"}
					onClick={() => setActiveTab("pending")}
				/>
				<SummaryStatCard
					label={SELLER_ORDER_TAB_LABEL.in_transit}
					value={formatNullableCount(displayTabCounts.in_transit)}
					tint="info"
					icon={<IconTruck />}
					active={activeTab === "in_transit"}
					onClick={() => setActiveTab("in_transit")}
				/>
				<SummaryStatCard
					label={SELLER_ORDER_TAB_LABEL.completed}
					value={formatNullableCount(displayTabCounts.completed)}
					tint="primary"
					icon={<IconCheck />}
					active={activeTab === "completed"}
					onClick={() => setActiveTab("completed")}
				/>
				<SummaryStatCard
					label={SELLER_ORDER_TAB_LABEL.aftersale}
					value={formatNullableCount(displayTabCounts.aftersale)}
					tint="accent"
					icon={<IconBell />}
					active={activeTab === "aftersale"}
					onClick={() => setActiveTab("aftersale")}
				/>
			</div>

			<RealtimeSyncNotice status={realtimeStatus} />

			{isAfterSaleTab ? (
				<AfterSalePanel
					records={afterSaleRecords}
					loading={afterSaleLoading}
					showClosed={afterSaleShowClosed}
					group={afterSaleGroup}
					search={search}
					onGroupChange={setAfterSaleGroup}
					onRefresh={handleRefresh}
					initialCaseNo={initialCaseNo}
					onInitialCaseConsumed={() => {
						void setQueryCaseNoParam(null);
					}}
				/>
			) : (
				<OrdersTabBody
					loading={loading}
					scopedOrders={scopedOrders}
					visible={pagedVisible}
					search={search}
					openDetail={setDetailOrderNo}
					afterSaleLookup={afterSaleLookup}
					handleRefresh={handleRefresh}
					hasMore={hasMore}
					loadMore={loadMore}
				/>
			)}

			<SellerOrderDetailDrawer
				open={openDetailOrderNo !== null}
				orderNo={openDetailOrderNo}
				onMutated={handleRefresh}
				onClose={() => {
					setDetailOrderNo(null);
					if (queryFocusOrderNo) {
						setDismissedFocusOrderNo(queryFocusOrderNo);
						void setFocusOrderNoParam(null);
					}
					void handleRefresh();
				}}
			/>
		</SellerPageShell>
	);
}

interface OrdersTabBodyProps {
	loading: boolean;
	scopedOrders: ReadonlyArray<Order>;
	visible: ReadonlyArray<Order>;
	search: string;
	/** Open the full order detail in the right-side drawer. */
	openDetail: (orderNo: string) => void;
	afterSaleLookup: Map<string, AfterSaleCase>;
	handleRefresh: () => void | Promise<void>;
	hasMore: boolean;
	loadMore: () => void | Promise<void>;
}

function OrdersTabBody({
	loading,
	scopedOrders,
	visible,
	search,
	openDetail,
	afterSaleLookup,
	handleRefresh,
	hasMore,
	loadMore,
}: OrdersTabBodyProps) {
	const [expandedMobileOrderNo, setExpandedMobileOrderNo] = React.useState<
		string | null
	>(null);
	React.useEffect(() => {
		setExpandedMobileOrderNo((current) =>
			current && !visible.some((order) => order.orderNo === current)
				? null
				: current,
		);
	}, [visible]);

	return (
		<>
			<div
				className="seller-orders__card seller-orders__desktop-view"
				data-loading={loading && scopedOrders.length > 0 ? "true" : undefined}
			>
				<ScrollableTableRegion label="訂單表格">
					<table className="seller-orders__table seller-orders__table--orders">
						<thead>
							<tr>
								<th>訂單編號</th>
								<th>顧客資訊</th>
								<th>商品</th>
								<th className="is-center">數量</th>
								<th className="is-right">金額</th>
								<th className="is-center">訂單狀態</th>
								<th className="is-center">操作</th>
							</tr>
						</thead>
						<tbody>
							{loading && scopedOrders.length === 0 ? (
								<SellerOrdersSkeletonRows rows={6} />
							) : visible.length === 0 ? (
								<tr>
									<td colSpan={7} className="seller-orders__empty">
										<SellerEmptyState
											variant="orders"
											searchQuery={search}
											seamless
										/>
									</td>
								</tr>
							) : (
								visible.map((o) => (
									<OrderRow
										key={o.orderNo}
										order={o}
										onOpenDetail={() => openDetail(o.orderNo)}
										afterSale={afterSaleLookup.get(o.orderNo)}
										onChanged={handleRefresh}
									/>
								))
							)}
						</tbody>
					</table>
				</ScrollableTableRegion>
				{hasMore && (
					<div className="seller-orders__more">
						<Button
							variant="bordered"
							color="default"
							size="sm"
							onClick={() => void loadMore()}
						>
							載入更多
						</Button>
					</div>
				)}
			</div>

			<section
				className="seller-orders__mobile-view"
				aria-label="訂單清單"
				aria-busy={loading && scopedOrders.length > 0 ? true : undefined}
			>
				{loading && scopedOrders.length === 0 ? (
					<div className="seller-orders__mobile-loading" role="status">
						<TruckSpinner size={24} label="載入訂單中" />
						<span>載入訂單中…</span>
					</div>
				) : visible.length === 0 ? (
					<div className="seller-orders__mobile-empty">
						<SellerEmptyState variant="orders" searchQuery={search} seamless />
					</div>
				) : (
					<ul className="seller-orders__mobile-list">
						{visible.map((order) => (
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
									afterSale={afterSaleLookup.get(order.orderNo)}
									onChanged={handleRefresh}
								/>
							</li>
						))}
					</ul>
				)}

				{hasMore && (
					<div className="seller-orders__more seller-orders__mobile-more">
						<Button
							variant="bordered"
							color="default"
							size="sm"
							onClick={() => void loadMore()}
						>
							載入更多
						</Button>
					</div>
				)}
			</section>
		</>
	);
}

interface OrderRowProps {
	order: Order;
	/** Open the full order detail in the right-side drawer. */
	onOpenDetail: () => void;
	afterSale: AfterSaleCase | undefined;
	onChanged: () => void | Promise<void>;
}

interface MobileOrderCardProps extends OrderRowProps {
	expanded: boolean;
	onToggleExpanded: () => void;
}

function MobileOrderCard({
	order,
	expanded,
	onToggleExpanded,
	onOpenDetail,
	afterSale,
	onChanged,
}: MobileOrderCardProps) {
	const headingId = React.useId();
	const detailsId = React.useId();
	const firstItem = order.items?.[0];
	const itemCount = (order.items ?? []).reduce(
		(sum, item) => sum + Number(item.quantity || 0),
		0,
	);
	const createdLabel = formatTaipeiDateTime(order.createdAt);
	const isShipDeadline =
		order.status === "paid" || order.status === "preparing";
	const deadlineLabel = formatDeadline(order.autoCancelAt);

	return (
		<article
			className={[
				"seller-orders__mobile-card",
				expanded ? "seller-orders__mobile-card--expanded" : "",
				afterSale ? "seller-orders__mobile-card--has-case" : "",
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
					{expanded ? "收合訂單摘要" : "展開訂單摘要"}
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
					<span className="visually-hidden">查看訂單詳情</span>
					<span className="seller-orders__mobile-card-meta">
						<small className="seller-orders__mobile-card-time">
							{createdLabel}
						</small>
						{deadlineLabel && (
							<span
								className={[
									"seller-orders__mobile-card-deadline",
									isShipDeadline
										? "seller-orders__mobile-card-deadline--ship"
										: "seller-orders__mobile-card-deadline--cancel",
								].join(" ")}
							>
								{isShipDeadline ? "出貨期限" : "取消期限"} {deadlineLabel}
							</span>
						)}
					</span>

					<span className="seller-orders__mobile-card-summary">
						<MobileBuyerName
							buyerName={order.buyerName}
							buyerId={order.buyerId}
						/>
						<strong className="seller-orders__mobile-card-amount">
							NT$ {Number(order.totalActualAmount || 0).toLocaleString()}
						</strong>
					</span>

					<span className="seller-orders__mobile-card-product">
						<span
							className="seller-orders__mobile-card-thumb"
							aria-hidden="true"
						>
							{firstItem?.image ? (
								<AppImage
									src={firstItem.image}
									alt=""
									width={44}
									height={44}
									sizes="44px"
									preset="thumb"
								/>
							) : (
								<AppIcon name="image" size={24} />
							)}
						</span>
						<span className="seller-orders__mobile-card-product-text">
							<strong>{firstItem?.name?.trim() || "—"}</strong>
							<small>共 {itemCount} 件</small>
						</span>
					</span>

					{afterSale && (
						<span className="seller-orders__mobile-card-facts">
							<span>售後待處理</span>
						</span>
					)}
				</button>

				<div className="seller-orders__mobile-card-actions">
					<button
						type="button"
						className="seller-orders__mobile-card-detail"
						onClick={onOpenDetail}
					>
						查看詳情
					</button>
					<OrderActionsMenu
						order={order}
						onOpenDetail={onOpenDetail}
						onChanged={onChanged}
					/>
				</div>
			</div>
		</article>
	);
}

function MobileBuyerName({
	buyerName,
	buyerId,
}: {
	buyerName?: string;
	buyerId?: string;
}) {
	const snapshotName = buyerName?.trim() || "";
	const currentProfile = useSellerCustomerLookup(buyerId, {
		enabled: !snapshotName,
	});
	return (
		<strong className="seller-orders__mobile-card-buyer">
			{snapshotName || currentProfile?.name.trim() || "會員"}
		</strong>
	);
}

function OrderStatusSummary({
	order,
	className,
}: {
	order: Order;
	className?: string;
}) {
	return (
		<span
			className={["seller-orders__status-stack", className]
				.filter(Boolean)
				.join(" ")}
		>
			<span className={`seller-orders__status ${statusClass(order.status)}`}>
				{STATUS_LABEL[order.status] || order.status}
			</span>
		</span>
	);
}

function OrderRow({
	order,
	onOpenDetail,
	afterSale,
	onChanged,
}: OrderRowProps) {
	const firstItem = order.items?.[0];
	const itemCount = (order.items ?? []).reduce(
		(sum, it) => sum + Number(it.quantity || 0),
		0,
	);
	const createdLabel = formatTaipeiDateTime(order.createdAt);
	const isShipDeadline =
		order.status === "paid" || order.status === "preparing";
	const deadlineLabel = formatDeadline(order.autoCancelAt);

	return (
		<tr
			className={[
				"seller-orders__row",
				"seller-orders__row--clickable",
				afterSale ? "seller-orders__row--has-case" : "",
			]
				.filter(Boolean)
				.join(" ")}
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
						<small>{createdLabel}</small>
						{deadlineLabel && (
							<small
								className={[
									"seller-orders__deadline",
									isShipDeadline
										? "seller-orders__deadline--ship"
										: "seller-orders__deadline--cancel",
								].join(" ")}
							>
								{isShipDeadline ? "出貨期限" : "取消期限"} {deadlineLabel}
							</small>
						)}
					</span>
				</button>
			</td>
			<td>
				<BuyerCell
					avatar={order.buyerAvatar}
					buyerName={order.buyerName}
					buyerId={order.buyerId}
					hasAfterSale={Boolean(afterSale)}
				/>
			</td>
			<td className="seller-orders__product">
				<div className="seller-orders__product-cell">
					<span className="seller-orders__product-thumb" aria-hidden="true">
						{firstItem?.image ? (
							<AppImage
								src={firstItem.image}
								alt=""
								width={40}
								height={40}
								sizes="40px"
								preset="thumb"
							/>
						) : (
							<AppIcon name="image" size={24} />
						)}
					</span>
					<span className="seller-orders__product-text">
						<strong>{firstItem?.name?.trim() || "—"}</strong>
						{(order.items?.length ?? 0) > 1 && (
							<small>等 {order.items?.length} 項</small>
						)}
					</span>
				</div>
			</td>
			<td className="is-center">{itemCount}</td>
			<td className="is-right seller-orders__amount">
				NT$ {Number(order.totalActualAmount || 0).toLocaleString()}
			</td>
			<td className="is-center">
				<OrderStatusSummary order={order} />
			</td>
			<td className="is-center">
				<div className="seller-orders__actions">
					<button
						type="button"
						className="seller-orders__action seller-orders__action--secondary"
						onClick={(e) => {
							e.stopPropagation();
							onOpenDetail();
						}}
					>
						查看詳情
					</button>
					<OrderActionsMenu
						order={order}
						onOpenDetail={onOpenDetail}
						onChanged={onChanged}
					/>
				</div>
			</td>
		</tr>
	);
}

function statusClass(status: string): string {
	switch (status) {
		case "pending_payment":
		case "paid":
		case "preparing":
			return "seller-orders__status--pending";
		case "shipping_abnormal":
			return "seller-orders__status--urgent";
		case "waiting_pickup":
			return "seller-orders__status--warning";
		case "shipping":
		case "delivered":
			return "seller-orders__status--shipping";
		case "completed":
			return "seller-orders__status--complete";
		case "partially_refunded":
			return "seller-orders__status--warning";
		case "refunded":
		case "after_sale":
			return "seller-orders__status--alert";
		case "cancelled":
			return "seller-orders__status--muted";
		default:
			return "seller-orders__status--pending";
	}
}

function BuyerCell({
	avatar,
	buyerName,
	buyerId,
	hasAfterSale,
}: {
	avatar?: string;
	buyerName?: string;
	buyerId?: string;
	hasAfterSale: boolean;
}) {
	const snapshotName = buyerName?.trim() || "";
	const currentProfile = useSellerCustomerLookup(buyerId, {
		enabled: !snapshotName,
	});
	const primary = snapshotName || currentProfile?.name.trim() || "會員";
	const resolvedAvatar = avatar || currentProfile?.avatar;
	const initial = primary.charAt(0);
	const crmHref = buyerId
		? `/seller-center/customers/${encodeURIComponent(buyerId)}`
		: null;
	const showDot = hasAfterSale;
	const dotLabel = hasAfterSale ? "待處理售後" : "";
	return (
		<div className="seller-orders__buyer">
			<span className="seller-orders__buyer-avatar" aria-hidden="true">
				{resolvedAvatar ? (
					<AppImage
						src={resolvedAvatar}
						alt=""
						width={36}
						height={36}
						sizes="36px"
						preset="avatar"
					/>
				) : (
					<span className="seller-orders__buyer-initial">{initial}</span>
				)}
				{showDot && (
					<span
						role="img"
						aria-label={dotLabel}
						title={dotLabel}
						className="seller-orders__buyer-alert"
					/>
				)}
			</span>
			<span className="seller-orders__buyer-text">
				{crmHref ? (
					<Link
						href={crmHref}
						className="seller-orders__buyer-link"
						onClick={(event) => event.stopPropagation()}
					>
						<strong>{primary}</strong>
					</Link>
				) : (
					<strong>{primary}</strong>
				)}
			</span>
		</div>
	);
}

function IconSearch() {
	return <AppIcon name="search" />;
}
function IconDownload() {
	return <AppIcon name="download" />;
}
function IconPackage() {
	return <AppIcon name="box" />;
}
function IconTruck() {
	return <AppIcon name="truck" />;
}
function IconCheck() {
	return <AppIcon name="check" />;
}
function IconBell() {
	return <AppIcon name="notification" />;
}
function IconMore() {
	return <AppIcon name="more" />;
}

function OrderActionsMenu({
	order,
	onOpenDetail,
	onChanged,
}: {
	order: Order;
	onOpenDetail: () => void;
	onChanged: () => void | Promise<void>;
}) {
	const [open, setOpen] = React.useState(false);
	const [cancelOpen, setCancelOpen] = React.useState(false);
	const rootRef = React.useRef<HTMLDivElement>(null);
	const openChat = useChatDrawerStore((state) => state.openChat);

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

	const canCancel = order.status === "paid" || order.status === "preparing";
	const buyerId = order.buyerId;

	return (
		<div className="seller-orders__menu" ref={rootRef}>
			<button
				type="button"
				className="seller-orders__action-icon"
				aria-label="更多操作"
				aria-haspopup="menu"
				aria-expanded={open}
				onClick={(e) => {
					e.stopPropagation();
					setOpen((v) => !v);
				}}
			>
				<IconMore />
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
						查看詳情
					</button>
					{buyerId && (
						<button
							type="button"
							role="menuitem"
							onClick={() => {
								setOpen(false);
								openChat(buyerId, {
									name: order.buyerName,
									avatar: order.buyerAvatar,
								});
							}}
						>
							聯絡買家
						</button>
					)}
					{canCancel && (
						<button
							type="button"
							role="menuitem"
							className="is-danger"
							onClick={() => {
								setOpen(false);
								setCancelOpen(true);
							}}
						>
							取消訂單
						</button>
					)}
				</div>
			)}
			{cancelOpen && (
				<CancelOrderDialog
					order={order}
					onClose={() => setCancelOpen(false)}
					onDone={async () => {
						setCancelOpen(false);
						await onChanged();
					}}
				/>
			)}
		</div>
	);
}
