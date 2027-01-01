"use client";

import { useQuery as useConnectQuery } from "@connectrpc/connect-query";
import { PaymentAdminService } from "@hawkr/api/gen/hawkr/admin/payment/v1alpha1/payment_pb";
import {
	PaymentMovementKind,
	PaymentMovementStatus,
	PaymentRefundStatus,
	PaymentStatus,
	SettlementBlockedReason,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import {
	MaterialSymbol,
	type MaterialSymbolName,
} from "@hawkr/icons/material-symbol";
import { useSearchParams } from "next/navigation";
import type React from "react";
import { useMemo, useState } from "react";
import {
	BuyerReference,
	StoreReference,
} from "@/components/reference/Reference";
import { StatusBadge } from "@/components/UI";
import { parseAnomalyHandoff } from "@/features/delegated-operations/anomaly-handoff";
import { connectErrorText } from "@/lib/error-text";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	previousPage,
} from "@/lib/keyset-pages";
import DisputeAction from "./DisputeAction";
import DuplicateRefundAction from "./DuplicateRefundAction";
import {
	DISPUTE_TEXT,
	disputeRow,
	listPaymentDisputesRequest,
} from "./dispute-list";
import HandleRefundAction from "./HandleRefundAction";
import {
	BLOCKED_REASON_OPTIONS,
	blockedReasonText,
	blockedRow,
	changeRefundFilters,
	DEFAULT_BLOCKED_FILTERS,
	DEFAULT_MOVEMENT_FILTERS,
	DEFAULT_PAYMENT_FILTERS,
	DEFAULT_REFUND_FILTERS,
	duplicateRow,
	listBlockedSettlementsRequest,
	listPaymentMovementsRequest,
	listPaymentRefundDuplicatesRequest,
	listPaymentRefundsRequest,
	listPaymentsRequest,
	MOVEMENT_KIND_OPTIONS,
	MOVEMENT_STATUS_OPTIONS,
	movementKindText,
	movementRow,
	movementStatusText,
	PAYMENT_STATUS_OPTIONS,
	paymentRow,
	paymentStatusText,
	REFUND_STATUS_OPTIONS,
	refundRow,
	refundStatusText,
} from "./payment-lists";
import RecordExternalPayoutAction from "./RecordExternalPayoutAction";
import ResolveAnomalyAction from "./ResolveAnomalyAction";
import RetrySettlementAction from "./RetrySettlementAction";

type TabKey = "payments" | "refunds" | "grants" | "blocked" | "disputes";

const TABS: Array<{ key: TabKey; label: string; icon: MaterialSymbolName }> = [
	{ key: "payments", label: "付款異常", icon: "credit_card" },
	{ key: "refunds", label: "退款異常", icon: "money_off" },
	{ key: "grants", label: "轉帳與收回", icon: "paid" },
	{ key: "blocked", label: "待補／待收回的訂單", icon: "pending_actions" },
	{ key: "disputes", label: "銀行爭議", icon: "account_balance" },
];

const thStyle: React.CSSProperties = {
	padding: "12px 16px",
	textAlign: "left",
	fontSize: 13,
	fontWeight: 600,
	color: "#374151",
	whiteSpace: "nowrap",
};

const tdStyle: React.CSSProperties = {
	padding: "14px 16px",
	fontSize: 14,
	color: "#374151",
	verticalAlign: "middle",
};

function pageBtnStyle(disabled: boolean): React.CSSProperties {
	return {
		background: "white",
		border: "1px solid #dadada",
		borderRadius: 8,
		padding: "6px 14px",
		fontSize: 14,
		fontWeight: 600,
		color: disabled ? "#9ca3af" : "#374151",
		cursor: disabled ? "not-allowed" : "pointer",
		opacity: disabled ? 0.6 : 1,
	};
}

function StateRow({
	loading,
	empty,
	colSpan,
	emptyText = "暫無異常資料",
	children,
}: {
	loading: boolean;
	empty: boolean;
	colSpan: number;
	emptyText?: string;
	children: React.ReactNode;
}) {
	if (loading) {
		return (
			<tr>
				<td
					colSpan={colSpan}
					style={{ textAlign: "center", padding: 40, color: "#9ca3af" }}
				>
					載入中...
				</td>
			</tr>
		);
	}
	if (empty) {
		return (
			<tr>
				<td
					colSpan={colSpan}
					style={{ textAlign: "center", padding: 40, color: "#9ca3af" }}
				>
					{emptyText}
				</td>
			</tr>
		);
	}
	return <>{children}</>;
}

const actionBtnStyle: React.CSSProperties = {
	border: "1px solid var(--admin-primary-strong)",
	background: "white",
	color: "var(--admin-primary-strong)",
	borderRadius: 6,
	padding: "4px 10px",
	fontSize: 13,
	fontWeight: 600,
	cursor: "pointer",
	marginRight: 6,
};

const subTextStyle: React.CSSProperties = { fontSize: 12, color: "#9ca3af" };

function KeysetPagination({
	page,
	hasNext,
	onPrevious,
	onNext,
}: {
	page: number;
	hasNext: boolean;
	onPrevious: () => void;
	onNext: () => void;
}) {
	if (page <= 1 && !hasNext) return null;
	return (
		<div
			style={{
				display: "flex",
				justifyContent: "center",
				alignItems: "center",
				gap: 16,
				marginTop: 16,
			}}
		>
			<button
				type="button"
				onClick={onPrevious}
				disabled={page <= 1}
				style={pageBtnStyle(page <= 1)}
			>
				<MaterialSymbol name="keyboard_arrow_left" /> 上一頁
			</button>
			<span style={{ color: "#6b7280" }}>第 {page} 頁</span>
			<button
				type="button"
				onClick={onNext}
				disabled={!hasNext}
				style={pageBtnStyle(!hasNext)}
			>
				下一頁 <MaterialSymbol name="keyboard_arrow_right" />
			</button>
		</div>
	);
}

function ErrorRow({
	error,
	colSpan,
	onRetry,
}: {
	error: unknown;
	colSpan: number;
	onRetry: () => void;
}) {
	return (
		<tr>
			<td
				colSpan={colSpan}
				role="alert"
				style={{ textAlign: "center", padding: 40, color: "#b91c1c" }}
			>
				<div>{connectErrorText(error, "讀取失敗")}</div>
				<button
					type="button"
					style={{ ...actionBtnStyle, marginTop: 8 }}
					onClick={onRetry}
				>
					重試
				</button>
			</td>
		</tr>
	);
}

function OrderNoFilter({
	initial,
	onApply,
}: {
	initial: string;
	onApply: (orderNo: string) => void;
}) {
	const [value, setValue] = useState(initial);
	return (
		<input
			className="filter-select"
			type="text"
			placeholder="訂單編號"
			aria-label="訂單編號"
			value={value}
			onChange={(e) => setValue(e.target.value)}
			onKeyDown={(e) => {
				if (e.key === "Enter") onApply(value.trim());
			}}
		/>
	);
}

function ReasonCell({ values }: { values: readonly string[] }) {
	const shown = values.filter((v) => v !== "");
	if (shown.length === 0) return <>—</>;
	return (
		<>
			{shown.map((v) => (
				<div key={v} style={{ wordBreak: "break-all" }}>
					{v}
				</div>
			))}
		</>
	);
}

function PaymentAnomaliesTab({ orderNo }: { orderNo: string }) {
	const [filters, setFilters] = useState({
		...DEFAULT_PAYMENT_FILTERS,
		orderNo,
	});
	const [pageTokens, setPageTokens] = useState(firstPage);
	const list = useConnectQuery(
		PaymentAdminService.method.listPayments,
		listPaymentsRequest(filters, currentToken(pageTokens)),
	);
	const rows = (list.data?.payments ?? []).map(paymentRow);
	const next = list.data?.nextPageToken ?? "";

	const change = (patch: Partial<typeof filters>) => {
		setFilters((f) => ({ ...f, ...patch }));
		setPageTokens(firstPage());
	};

	return (
		<div>
			<div
				className="filters"
				style={{ display: "flex", gap: 12, marginBottom: 16, flexWrap: "wrap" }}
			>
				<select
					className="filter-select"
					aria-label="付款狀態"
					value={filters.status}
					onChange={(e) =>
						change({ status: Number(e.target.value) as PaymentStatus })
					}
				>
					<option value={PaymentStatus.UNSPECIFIED}>所有付款狀態</option>
					{PAYMENT_STATUS_OPTIONS.map((s) => (
						<option key={s} value={s}>
							{paymentStatusText(s)}
						</option>
					))}
				</select>
				<OrderNoFilter
					initial={filters.orderNo}
					onApply={(orderNo) => change({ orderNo })}
				/>
			</div>

			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th style={thStyle}>付款編號</th>
							<th style={thStyle}>訂單 / 買家</th>
							<th style={thStyle}>金額</th>
							<th style={thStyle}>金流商</th>
							<th style={thStyle}>狀態</th>
							<th style={thStyle}>錯誤 / 原因</th>
							<th style={thStyle}>建立時間</th>
							<th style={thStyle}>操作</th>
						</tr>
					</thead>
					<tbody>
						{list.error ? (
							<ErrorRow
								error={list.error}
								colSpan={8}
								onRetry={() => void list.refetch()}
							/>
						) : (
							<StateRow
								loading={list.isLoading}
								empty={rows.length === 0}
								colSpan={8}
							>
								{rows.map((r) => (
									<tr key={r.id}>
										<td style={tdStyle}>
											<div style={{ fontWeight: 600 }}>{r.id}</div>
											<div style={subTextStyle}>{r.externalPaymentId}</div>
										</td>
										<td style={tdStyle}>
											{r.orders.map((o) => (
												<div key={`${o.orderNo}:${o.storeId}`}>
													<div>{o.orderNo}</div>
													<div style={subTextStyle}>
														店 <StoreReference id={o.storeId} />
													</div>
												</div>
											))}
											<div style={subTextStyle}>
												買 <BuyerReference id={r.buyerId} />
											</div>
										</td>
										<td style={tdStyle}>{r.amount}</td>
										<td style={tdStyle}>{r.provider}</td>
										<td style={tdStyle}>
											<StatusBadge variant={r.statusVariant}>
												{r.status}
											</StatusBadge>
										</td>
										<td style={tdStyle}>
											<ReasonCell values={[r.failureReason, r.lastError]} />
										</td>
										<td style={tdStyle}>{r.createTime}</td>
										<td style={tdStyle}>
											<ResolveAnomalyAction
												targets={r.resolveTargets}
												displayId={r.id}
											/>
										</td>
									</tr>
								))}
							</StateRow>
						)}
					</tbody>
				</table>
			</div>
			<KeysetPagination
				page={currentPage(pageTokens)}
				hasNext={next !== ""}
				onPrevious={() => setPageTokens(previousPage)}
				onNext={() => setPageTokens((t) => nextPage(t, next))}
			/>
		</div>
	);
}

function RefundAnomaliesTab({ orderNo }: { orderNo: string }) {
	const [filters, setFilters] = useState({
		...DEFAULT_REFUND_FILTERS,
		orderNo,
	});
	const searchParams = useSearchParams();
	const [duplicates, setDuplicates] = useState(
		searchParams?.get("list") === "duplicates",
	);
	const [pageTokens, setPageTokens] = useState(firstPage);
	const list = useConnectQuery(
		PaymentAdminService.method.listPaymentRefunds,
		listPaymentRefundsRequest(filters, currentToken(pageTokens)),
		{ enabled: !duplicates },
	);
	const rows = (list.data?.refunds ?? []).map((r) => refundRow(r));
	const next = list.data?.nextPageToken ?? "";

	const change = (patch: Partial<typeof filters>) => {
		setFilters((f) => changeRefundFilters(f, patch));
		setPageTokens(firstPage());
	};

	return (
		<div>
			<div
				className="filters"
				style={{
					display: "flex",
					gap: 12,
					marginBottom: 16,
					flexWrap: "wrap",
					alignItems: "center",
				}}
			>
				<select
					className="filter-select"
					aria-label="退款狀態"
					value={filters.status}
					disabled={duplicates}
					onChange={(e) =>
						change({ status: Number(e.target.value) as PaymentRefundStatus })
					}
				>
					<option value={PaymentRefundStatus.UNSPECIFIED}>所有退款狀態</option>
					{REFUND_STATUS_OPTIONS.map((s) => (
						<option key={s} value={s}>
							{refundStatusText(s)}
						</option>
					))}
				</select>
				<OrderNoFilter
					initial={filters.orderNo}
					onApply={(orderNo) => change({ orderNo })}
				/>
				<label style={{ display: "flex", alignItems: "center", gap: 6 }}>
					<input
						type="checkbox"
						checked={filters.anomalyOnly}
						onChange={(e) => change({ anomalyOnly: e.target.checked })}
					/>
					只看異常
				</label>
				<label style={{ display: "flex", alignItems: "center", gap: 6 }}>
					<input
						type="checkbox"
						checked={duplicates}
						onChange={(e) => {
							setDuplicates(e.target.checked);
							setPageTokens(firstPage());
						}}
					/>
					重複退款
				</label>
			</div>

			{duplicates ? (
				<RefundDuplicatesTable
					key={filters.orderNo}
					orderNo={filters.orderNo}
				/>
			) : (
				<>
					<div className="table-container">
						<table className="data-table">
							<thead>
								<tr>
									<th style={thStyle}>退款編號</th>
									<th style={thStyle}>訂單</th>
									<th style={thStyle}>金額</th>
									<th style={thStyle}>狀態</th>
									<th style={thStyle}>原因</th>
									<th style={thStyle}>建立時間</th>
									<th style={thStyle}>操作</th>
								</tr>
							</thead>
							<tbody>
								{list.error ? (
									<ErrorRow
										error={list.error}
										colSpan={7}
										onRetry={() => void list.refetch()}
									/>
								) : (
									<StateRow
										loading={list.isLoading}
										empty={rows.length === 0}
										colSpan={7}
									>
										{rows.map((r) => (
											<tr key={r.id}>
												<td style={tdStyle}>
													<div style={{ fontWeight: 600 }}>{r.id}</div>
													<div style={subTextStyle}>{r.externalRefundId}</div>
												</td>
												<td style={tdStyle}>
													<div>{r.orderNo}</div>
													<div style={subTextStyle}>{r.auto}</div>
												</td>
												<td style={tdStyle}>{r.amount}</td>
												<td style={tdStyle}>
													<StatusBadge variant={r.statusVariant}>
														{r.status}
													</StatusBadge>
													{r.waiting && (
														<div style={subTextStyle}>{r.waiting}</div>
													)}
												</td>
												<td style={tdStyle}>
													<ReasonCell values={[r.failureReason]} />
												</td>
												<td style={tdStyle}>{r.createTime}</td>
												<td style={tdStyle}>
													<ResolveAnomalyAction
														targets={r.resolveTargets}
														displayId={r.id}
													/>
													{r.handleTarget && (
														<HandleRefundAction target={r.handleTarget} />
													)}
												</td>
											</tr>
										))}
									</StateRow>
								)}
							</tbody>
						</table>
					</div>
					<KeysetPagination
						page={currentPage(pageTokens)}
						hasNext={next !== ""}
						onPrevious={() => setPageTokens(previousPage)}
						onNext={() => setPageTokens((t) => nextPage(t, next))}
					/>
				</>
			)}
		</div>
	);
}

function RefundDuplicatesTable({ orderNo }: { orderNo: string }) {
	const [pageTokens, setPageTokens] = useState(firstPage);
	const list = useConnectQuery(
		PaymentAdminService.method.listPaymentRefundDuplicates,
		listPaymentRefundDuplicatesRequest(orderNo, currentToken(pageTokens)),
	);
	const rows = (list.data?.duplicates ?? []).map(duplicateRow);
	const next = list.data?.nextPageToken ?? "";

	return (
		<>
			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th style={thStyle}>退款編號</th>
							<th style={thStyle}>訂單</th>
							<th style={thStyle}>金額</th>
							<th style={thStyle}>發現時間</th>
							<th style={thStyle}>操作</th>
						</tr>
					</thead>
					<tbody>
						{list.error ? (
							<ErrorRow
								error={list.error}
								colSpan={5}
								onRetry={() => void list.refetch()}
							/>
						) : (
							<StateRow
								loading={list.isLoading}
								empty={rows.length === 0}
								colSpan={5}
							>
								{rows.map((r) => (
									<tr key={r.id}>
										<td style={tdStyle}>
											<div style={{ fontWeight: 600 }}>{r.refundId}</div>
											<div style={subTextStyle}>{r.externalRefundId}</div>
										</td>
										<td style={tdStyle}>{r.orderNo}</td>
										<td style={tdStyle}>{r.amount}</td>
										<td style={tdStyle}>{r.foundTime}</td>
										<td style={tdStyle}>
											<DuplicateRefundAction
												duplicateId={r.id}
												orderNo={r.orderNo}
											/>
										</td>
									</tr>
								))}
							</StateRow>
						)}
					</tbody>
				</table>
			</div>
			<KeysetPagination
				page={currentPage(pageTokens)}
				hasNext={next !== ""}
				onPrevious={() => setPageTokens(previousPage)}
				onNext={() => setPageTokens((t) => nextPage(t, next))}
			/>
		</>
	);
}

function MovementAnomaliesTab({ orderNo }: { orderNo: string }) {
	const [filters, setFilters] = useState({
		...DEFAULT_MOVEMENT_FILTERS,
		orderNo,
	});
	const [pageTokens, setPageTokens] = useState(firstPage);
	const list = useConnectQuery(
		PaymentAdminService.method.listPaymentMovements,
		listPaymentMovementsRequest(filters, currentToken(pageTokens)),
	);
	const rows = (list.data?.movements ?? []).map(movementRow);
	const next = list.data?.nextPageToken ?? "";

	const change = (patch: Partial<typeof filters>) => {
		setFilters((f) => ({ ...f, ...patch }));
		setPageTokens(firstPage());
	};

	return (
		<div>
			<div
				className="filters"
				style={{ display: "flex", gap: 12, marginBottom: 16, flexWrap: "wrap" }}
			>
				<select
					className="filter-select"
					aria-label="移動狀態"
					value={filters.status}
					onChange={(e) =>
						change({ status: Number(e.target.value) as PaymentMovementStatus })
					}
				>
					<option value={PaymentMovementStatus.UNSPECIFIED}>
						所有移動狀態
					</option>
					{MOVEMENT_STATUS_OPTIONS.map((s) => (
						<option key={s} value={s}>
							{movementStatusText(s)}
						</option>
					))}
				</select>
				<select
					className="filter-select"
					aria-label="移動種類"
					value={filters.kind}
					onChange={(e) =>
						change({ kind: Number(e.target.value) as PaymentMovementKind })
					}
				>
					<option value={PaymentMovementKind.UNSPECIFIED}>轉帳與收回</option>
					{MOVEMENT_KIND_OPTIONS.map((k) => (
						<option key={k} value={k}>
							{movementKindText(k)}
						</option>
					))}
				</select>
				<OrderNoFilter
					initial={filters.orderNo}
					onApply={(orderNo) => change({ orderNo })}
				/>
			</div>

			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th style={thStyle}>編號</th>
							<th style={thStyle}>訂單 / 店家</th>
							<th style={thStyle}>種類</th>
							<th style={thStyle}>金額</th>
							<th style={thStyle}>狀態</th>
							<th style={thStyle}>原因</th>
							<th style={thStyle}>建立時間</th>
							<th style={thStyle}>操作</th>
						</tr>
					</thead>
					<tbody>
						{list.error ? (
							<ErrorRow
								error={list.error}
								colSpan={8}
								onRetry={() => void list.refetch()}
							/>
						) : (
							<StateRow
								loading={list.isLoading}
								empty={rows.length === 0}
								colSpan={8}
							>
								{rows.map((r) => (
									<tr key={r.id}>
										<td style={tdStyle}>
											<div style={{ fontWeight: 600 }}>{r.id}</div>
											<div style={subTextStyle}>{r.externalId}</div>
										</td>
										<td style={tdStyle}>
											<div>{r.orderNo}</div>
											<div style={subTextStyle}>
												店 <StoreReference id={r.storeId} />
											</div>
										</td>
										<td style={tdStyle}>{r.kind}</td>
										<td style={tdStyle}>{r.amount}</td>
										<td style={tdStyle}>
											<StatusBadge variant={r.statusVariant}>
												{r.status}
											</StatusBadge>
										</td>
										<td style={tdStyle}>
											<ReasonCell
												values={[r.failureReason, r.providerErrorCode]}
											/>
										</td>
										<td style={tdStyle}>{r.createTime}</td>
										<td style={tdStyle}>
											<ResolveAnomalyAction
												targets={r.resolveTargets}
												displayId={r.id}
											/>
										</td>
									</tr>
								))}
							</StateRow>
						)}
					</tbody>
				</table>
			</div>
			<KeysetPagination
				page={currentPage(pageTokens)}
				hasNext={next !== ""}
				onPrevious={() => setPageTokens(previousPage)}
				onNext={() => setPageTokens((t) => nextPage(t, next))}
			/>
		</div>
	);
}

function BlockedSettlementsTab({ orderNo }: { orderNo: string }) {
	const [filters, setFilters] = useState({
		...DEFAULT_BLOCKED_FILTERS,
		orderNo,
	});
	const [pageTokens, setPageTokens] = useState(firstPage);
	const list = useConnectQuery(
		PaymentAdminService.method.listBlockedSettlements,
		listBlockedSettlementsRequest(filters, currentToken(pageTokens)),
	);
	const rows = (list.data?.settlements ?? []).map(blockedRow);
	const next = list.data?.nextPageToken ?? "";

	const change = (patch: Partial<typeof filters>) => {
		setFilters((f) => ({ ...f, ...patch }));
		setPageTokens(firstPage());
	};

	return (
		<div>
			<p style={{ ...subTextStyle, marginBottom: 16 }}>
				已可轉帳、但應轉給店家的金額與實際轉出的金額不一致，而且系統目前無法自動處理的訂單。
			</p>
			<div
				className="filters"
				style={{ display: "flex", gap: 12, marginBottom: 16, flexWrap: "wrap" }}
			>
				<select
					className="filter-select"
					aria-label="原因"
					value={filters.reason}
					onChange={(e) =>
						change({
							reason: Number(e.target.value) as SettlementBlockedReason,
						})
					}
				>
					<option value={SettlementBlockedReason.UNSPECIFIED}>所有原因</option>
					{BLOCKED_REASON_OPTIONS.map((r) => (
						<option key={r} value={r}>
							{blockedReasonText(r)}
						</option>
					))}
				</select>
				<OrderNoFilter
					initial={filters.orderNo}
					onApply={(orderNo) => change({ orderNo })}
				/>
			</div>

			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th style={thStyle}>訂單編號</th>
							<th style={thStyle}>店家</th>
							<th style={thStyle}>原因</th>
							<th style={thStyle}>金額</th>
							<th style={thStyle}>最近一次被拒</th>
							<th style={thStyle}>開始時間</th>
							<th style={thStyle}>操作</th>
						</tr>
					</thead>
					<tbody>
						{list.error ? (
							<ErrorRow
								error={list.error}
								colSpan={7}
								onRetry={() => void list.refetch()}
							/>
						) : (
							<StateRow
								loading={list.isLoading}
								empty={rows.length === 0}
								colSpan={7}
								emptyText="目前沒有待補或待收回的訂單。"
							>
								{rows.map((r) => (
									<tr key={r.paymentOrderId}>
										<td style={tdStyle}>{r.orderNo}</td>
										<td style={tdStyle}>
											<StoreReference id={r.storeId} />
										</td>
										<td style={tdStyle}>{r.reason}</td>
										<td style={tdStyle}>{r.outstanding}</td>
										<td style={tdStyle}>{r.lastRefused}</td>
										<td style={tdStyle}>{r.blockedTime}</td>
										<td style={tdStyle}>
											<RetrySettlementAction
												paymentOrderId={r.paymentOrderId}
												orderNo={r.orderNo}
											/>
											{r.recordablePayout && (
												<RecordExternalPayoutAction
													paymentOrderId={r.paymentOrderId}
													orderNo={r.orderNo}
													amount={r.recordablePayout}
													amountText={r.outstanding}
												/>
											)}
										</td>
									</tr>
								))}
							</StateRow>
						)}
					</tbody>
				</table>
			</div>
			<KeysetPagination
				page={currentPage(pageTokens)}
				hasNext={next !== ""}
				onPrevious={() => setPageTokens(previousPage)}
				onNext={() => setPageTokens((t) => nextPage(t, next))}
			/>
		</div>
	);
}

function DisputesTab({
	orderNo,
	disputeId,
}: {
	orderNo: string;
	disputeId: string;
}) {
	const [filters, setFilters] = useState({
		orderNo,
		needsAssignmentOnly: false,
		disputeId,
	});
	const [pageTokens, setPageTokens] = useState(firstPage);
	const list = useConnectQuery(
		PaymentAdminService.method.listPaymentDisputes,
		listPaymentDisputesRequest(filters, currentToken(pageTokens)),
	);
	const rows = (list.data?.disputes ?? []).map(disputeRow);
	const next = list.data?.nextPageToken ?? "";

	const change = (patch: Partial<typeof filters>) => {
		setFilters((f) => ({ ...f, disputeId: "", ...patch }));
		setPageTokens(firstPage());
	};

	return (
		<div>
			<div
				className="filters"
				style={{ display: "flex", gap: 12, marginBottom: 16, flexWrap: "wrap" }}
			>
				<OrderNoFilter
					initial={filters.orderNo}
					onApply={(orderNo) => change({ orderNo })}
				/>
				<label style={{ display: "flex", alignItems: "center", gap: 6 }}>
					<input
						type="checkbox"
						checked={filters.needsAssignmentOnly}
						onChange={(e) => change({ needsAssignmentOnly: e.target.checked })}
					/>
					{DISPUTE_TEXT.needsAssignmentOnly}
				</label>
			</div>

			<div className="table-container">
				<table className="data-table">
					<thead>
						<tr>
							<th style={thStyle}>爭議編號</th>
							<th style={thStyle}>訂單</th>
							<th style={thStyle}>爭議金額</th>
							<th style={thStyle}>實際扣款</th>
							<th style={thStyle}>狀態</th>
							<th style={thStyle}>向誰收</th>
							<th style={thStyle}>開立時間</th>
							<th style={thStyle}>操作</th>
						</tr>
					</thead>
					<tbody>
						{list.error ? (
							<ErrorRow
								error={list.error}
								colSpan={8}
								onRetry={() => void list.refetch()}
							/>
						) : (
							<StateRow
								loading={list.isLoading}
								empty={rows.length === 0}
								colSpan={8}
								emptyText={DISPUTE_TEXT.empty}
							>
								{rows.map((r) => (
									<tr key={r.id}>
										<td style={tdStyle}>{r.externalDisputeId}</td>
										<td style={tdStyle}>
											{r.orderNos.map((o) => (
												<div key={o}>{o}</div>
											))}
										</td>
										<td style={tdStyle}>{r.amount}</td>
										<td style={tdStyle}>{r.debited}</td>
										<td style={tdStyle}>
											<StatusBadge variant={r.statusVariant}>
												{r.status}
											</StatusBadge>
										</td>
										<td style={tdStyle}>
											{r.chargedTo.map((line) => (
												<div key={line}>{line}</div>
											))}
										</td>
										<td style={tdStyle}>{r.openTime}</td>
										<td style={tdStyle}>
											<div
												style={{ display: "flex", gap: 8, flexWrap: "wrap" }}
											>
												{r.actions.map((a) => (
													<DisputeAction
														key={a.action}
														action={a.action}
														title={a.title}
														target={r.target}
													/>
												))}
											</div>
										</td>
									</tr>
								))}
							</StateRow>
						)}
					</tbody>
				</table>
			</div>
			<KeysetPagination
				page={currentPage(pageTokens)}
				hasNext={next !== ""}
				onPrevious={() => setPageTokens(previousPage)}
				onNext={() => setPageTokens((t) => nextPage(t, next))}
			/>
		</div>
	);
}

export default function AnomaliesPage() {
	const searchParams = useSearchParams();
	const handoff = useMemo(
		() => parseAnomalyHandoff(searchParams),
		[searchParams],
	);
	const [tab, setTab] = useState<TabKey>(handoff.tab ?? "payments");
	const orderNo = handoff.orderNo ?? "";

	return (
		<div>
			<div className="page-header">
				<div>
					<div className="page-title">異常監控</div>
					<div className="page-subtitle">
						付款 / 退款 / 轉帳與收回 跨服務異常集中處理（issue #1327）
					</div>
				</div>
			</div>

			{handoff.orderNo ? (
				<div
					role="note"
					style={{
						display: "flex",
						alignItems: "center",
						gap: 8,
						marginBottom: 16,
						padding: "10px 14px",
						borderRadius: 8,
						border: "1px solid #f0c987",
						background: "#fff7e6",
						color: "#374151",
						fontSize: 14,
					}}
				>
					<MaterialSymbol name="swap_horiz" />
					<span>
						已帶入訂單 <strong>{handoff.orderNo}</strong>
						{handoff.storeId ? (
							<>
								（賣家 <StoreReference id={handoff.storeId} />）
							</>
						) : (
							""
						)}
						。此處為治理入口，處置以目前的 ADM 身分執行。
					</span>
				</div>
			) : null}

			<div
				style={{
					display: "flex",
					gap: 8,
					marginBottom: 20,
					flexWrap: "wrap",
				}}
			>
				{TABS.map((t) => (
					<button
						type="button"
						key={t.key}
						onClick={() => setTab(t.key)}
						style={{
							display: "flex",
							alignItems: "center",
							gap: 6,
							padding: "8px 16px",
							borderRadius: 8,
							border: "1px solid",
							borderColor:
								tab === t.key ? "var(--admin-primary-strong)" : "#dadada",
							background:
								tab === t.key ? "var(--admin-primary-strong)" : "white",
							color: tab === t.key ? "white" : "#374151",
							fontWeight: 600,
							cursor: "pointer",
						}}
					>
						<MaterialSymbol name={t.icon} />
						{t.label}
					</button>
				))}
			</div>

			{tab === "payments" && <PaymentAnomaliesTab orderNo={orderNo} />}
			{tab === "refunds" && <RefundAnomaliesTab orderNo={orderNo} />}
			{tab === "grants" && <MovementAnomaliesTab orderNo={orderNo} />}
			{tab === "blocked" && <BlockedSettlementsTab orderNo={orderNo} />}
			{tab === "disputes" && (
				<DisputesTab orderNo={orderNo} disputeId={handoff.disputeId ?? ""} />
			)}
		</div>
	);
}
