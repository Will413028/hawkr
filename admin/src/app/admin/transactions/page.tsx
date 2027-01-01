"use client";

import { createQueryOptions, useTransport } from "@connectrpc/connect-query";
import {
	type AdminOrderListItem,
	OrderingAdminService,
} from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import { OrderStatus } from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useQueries } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import {
	BuyerReference,
	StoreReference,
} from "@/components/reference/Reference";
import { StatusBadge } from "@/components/UI";
import CopyIconButton from "@/components/UI/CopyIconButton";
import { errorMessage } from "@/lib/error-text";
import { firstPage, nextPage, type PageTokens } from "@/lib/keyset-pages";
import { referenceText } from "@/lib/reference/text";
import { useReferences } from "@/lib/reference/use-references";
import { amountText } from "../anomalies/payment-lists";
import {
	type OrderFilters,
	orderHref,
	orderListHref,
	parseOrderFilters,
	STATUS_TABS,
	searchOrdersRequest,
} from "./order-filters";
import {
	orderSourceText,
	orderStatusText,
	orderStatusVariant,
	timeText,
} from "./order-text";

const COLUMNS = 7;

export default function OrdersPage() {
	const router = useRouter();
	const searchParams = useSearchParams();
	const filters = parseOrderFilters(searchParams);
	const filterKey = orderListHref(filters);
	const change = (patch: Partial<OrderFilters>) =>
		router.replace(orderListHref({ ...filters, ...patch }));

	const [paging, setPaging] = useState<{ key: string; tokens: PageTokens }>(
		() => ({ key: filterKey, tokens: firstPage() }),
	);
	if (paging.key !== filterKey)
		setPaging({ key: filterKey, tokens: firstPage() });
	const tokens = paging.tokens;

	const transport = useTransport();
	const pages = useQueries({
		queries: tokens.map((token) => ({
			...createQueryOptions(
				OrderingAdminService.method.searchOrders,
				searchOrdersRequest(filters, token),
				{ transport },
			),
			refetchOnMount: "always" as const,
			refetchOnReconnect: false,
		})),
	});
	const first = pages[0];
	const last = pages[tokens.length - 1];
	const orders = pages.flatMap((page) => page.data?.orders ?? []);
	const failed = pages.find((page) => page.isError);
	const nextToken = last.isFetching ? "" : (last.data?.nextPageToken ?? "");

	const refresh = () => {
		setPaging({ key: filterKey, tokens: firstPage() });
		void first.refetch();
	};
	const loadMore = () => {
		setPaging({ key: filterKey, tokens: nextPage(tokens, nextToken) });
	};

	const errorBlock = failed && (
		<div className="adm-state-row adm-state-row--error">
			<div role="alert">{errorMessage(failed.error)}</div>
			<button
				type="button"
				className="btn adm-state-row__retry"
				onClick={() => void failed.refetch()}
			>
				<MaterialSymbol name="refresh" />
				重試
			</button>
		</div>
	);

	return (
		<div>
			<div className="page-header">
				<div>
					<div className="page-title">訂單管理</div>
				</div>
				<div className="header-actions">
					<button type="button" className="btn" onClick={refresh}>
						<MaterialSymbol name="refresh" />
						刷新
					</button>
				</div>
			</div>

			<div className="filter-bar">
				<OrderNoSearch
					key={filters.orderNo}
					applied={filters.orderNo}
					onApply={(orderNo) => change({ orderNo })}
				/>
				<div className="filter-tabs">
					{[OrderStatus.UNSPECIFIED, ...STATUS_TABS].map((status) => (
						<button
							key={status}
							type="button"
							className={`filter-tab ${filters.status === status ? "active" : ""}`}
							aria-pressed={filters.status === status}
							onClick={() => change({ status })}
						>
							{status === OrderStatus.UNSPECIFIED
								? "全部"
								: orderStatusText(status)}
						</button>
					))}
				</div>
			</div>

			{(filters.buyerId || filters.storeId) && (
				<div className="header-actions mb-20">
					{filters.buyerId && (
						<ReferenceChip
							kind="buyer"
							prefix="買家"
							id={filters.buyerId}
							removeLabel="移除買家篩選"
							onRemove={() => change({ buyerId: "" })}
						/>
					)}
					{filters.storeId && (
						<ReferenceChip
							kind="store"
							prefix="商店"
							id={filters.storeId}
							removeLabel="移除商店篩選"
							onRemove={() => change({ storeId: "" })}
						/>
					)}
				</div>
			)}

			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th>訂單編號 / 時間</th>
							<th>買家</th>
							<th>商店</th>
							<th>來源</th>
							<th>金額</th>
							<th>狀態</th>
							<th>操作</th>
						</tr>
					</thead>
					<tbody>
						{first.isPending ? (
							<tr>
								<td colSpan={COLUMNS} className="adm-state-row">
									載入中...
								</td>
							</tr>
						) : first.isError && !first.data ? (
							<tr>
								<td colSpan={COLUMNS}>{errorBlock}</td>
							</tr>
						) : orders.length === 0 ? (
							<tr>
								<td colSpan={COLUMNS} className="adm-state-row">
									尚無訂單
								</td>
							</tr>
						) : (
							orders.map((order) => (
								<OrderRow key={order.orderNo} order={order} />
							))
						)}
					</tbody>
				</table>
			</div>

			{first.data && errorBlock}
			{(nextToken !== "" || (tokens.length > 1 && last.isFetching)) && (
				<div className="pagination">
					<button
						type="button"
						className="btn-page"
						disabled={last.isFetching}
						onClick={loadMore}
					>
						{last.isFetching ? "載入中…" : "載入更多"}
					</button>
				</div>
			)}
		</div>
	);
}

function OrderRow({ order }: { order: AdminOrderListItem }) {
	return (
		<tr>
			<td>
				<div className="cell-main">{order.orderNo}</div>
				<div className="cell-sub">{timeText(order.placedAt)}</div>
			</td>
			<td>
				<div className="cell-main">
					<BuyerReference
						id={order.buyer?.buyerId}
						name={order.buyer?.displayName}
					/>
				</div>
				{order.buyer?.deleted && <div className="cell-sub">已刪除</div>}
			</td>
			<td>
				<div className="cell-main">
					<StoreReference
						id={order.store?.id}
						name={order.store?.name}
						code={order.store?.storeCode}
					/>
				</div>
			</td>
			<td>{orderSourceText(order.source)}</td>
			<td>{amountText(order.payableAmount)}</td>
			<td>
				<StatusBadge variant={orderStatusVariant(order.status)}>
					{orderStatusText(order.status)}
				</StatusBadge>
			</td>
			<td>
				<Link className="action-link" href={orderHref(order.orderNo)}>
					查看詳情
				</Link>
			</td>
		</tr>
	);
}

function OrderNoSearch({
	applied,
	onApply,
}: {
	applied: string;
	onApply: (orderNo: string) => void;
}) {
	const [draft, setDraft] = useState(applied);
	return (
		<form
			className="filter-search"
			onSubmit={(event) => {
				event.preventDefault();
				onApply(draft.trim());
			}}
		>
			<MaterialSymbol name="search" />
			<input
				type="search"
				aria-label="訂單編號（完整）"
				placeholder="訂單編號（完整）"
				value={draft}
				onChange={(e) => setDraft(e.target.value)}
			/>
		</form>
	);
}

function ReferenceChip({
	kind,
	prefix,
	id,
	removeLabel,
	onRemove,
}: {
	kind: "buyer" | "store";
	prefix: string;
	id: string;
	removeLabel: string;
	onRemove: () => void;
}) {
	const state = useReferences(kind, [id])(id);
	return (
		<>
			<FilterChip
				label={`${prefix}：${referenceText(kind, state)}`}
				removeLabel={removeLabel}
				onRemove={onRemove}
			/>
			{state.status === "error" && (
				<button type="button" className="btn" onClick={state.retry}>
					重試讀取{prefix}名稱
				</button>
			)}
			<CopyIconButton value={id} label={`${prefix}篩選的 ID`} />
		</>
	);
}

function FilterChip({
	label,
	removeLabel,
	onRemove,
}: {
	label: string;
	removeLabel: string;
	onRemove: () => void;
}) {
	return (
		<button
			type="button"
			className="btn"
			aria-label={removeLabel}
			onClick={onRemove}
		>
			{label}
			<MaterialSymbol name="close" />
		</button>
	);
}
