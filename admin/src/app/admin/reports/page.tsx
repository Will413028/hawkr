"use client";

import { useQuery } from "@connectrpc/connect-query";
import {
	type CaseOrder,
	ModerationAdminService,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Link from "next/link";
import { useState } from "react";
import { DeadlineText, StatusBadge } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	previousPage,
} from "@/lib/keyset-pages";
import { LIST_REFRESH_MS, useNow } from "@/lib/use-now";
import {
	CASE_ORDER_OPTIONS,
	CASE_STATE_FILTERS,
	type CaseFilters,
	caseRow,
	DEFAULT_CASE_FILTERS,
	listCasesRequest,
} from "../moderation/case-list";
import {
	TARGET_KIND_OPTIONS,
	targetKindText,
} from "../moderation/moderation-text";
import "@/styles/pages/MerchantManagement.css";

const COLUMNS = [
	"對象種類",
	"對象",
	"檢舉數",
	"嚴重度",
	"狀態",
	"處理期限",
	"開案時間",
	"停留時間",
] as const;

export default function ReportsAdminPage() {
	const [filters, setFilters] = useState<CaseFilters>(DEFAULT_CASE_FILTERS);
	const [pageTokens, setPageTokens] = useState(firstPage);
	const now = useNow(LIST_REFRESH_MS);
	const cases = useQuery(
		ModerationAdminService.method.listCases,
		listCasesRequest(filters, currentToken(pageTokens)),
	);
	const rows = (cases.data?.cases ?? []).map((kase) => caseRow(kase, now));
	const next = cases.data?.nextPageToken ?? "";
	const page = currentPage(pageTokens);

	const change = (patch: Partial<CaseFilters>) => {
		setFilters((f) => ({ ...f, ...patch }));
		setPageTokens(firstPage());
	};

	const renderState = () => {
		if (cases.isLoading) {
			return (
				<div className="merchant-table-state">
					<MaterialSymbol
						name="progress_activity"
						className="merchant-table-state-spinner"
					/>
					<p>載入中...</p>
				</div>
			);
		}
		if (cases.error) {
			return (
				<div className="merchant-table-state" role="alert">
					<MaterialSymbol name="error" />
					<p>{connectErrorText(cases.error, "案件讀取失敗")}</p>
					<button
						type="button"
						className="btn btn-sm"
						onClick={() => void cases.refetch()}
					>
						重試
					</button>
				</div>
			);
		}
		return (
			<div className="merchant-table-state">
				<MaterialSymbol name="check_circle" />
				<p>沒有符合條件的案件</p>
			</div>
		);
	};

	return (
		<div className="merchant-management">
			<div className="page-header">
				<div>
					<h1 className="page-title">檢舉案件</h1>
					<p className="page-subtitle">
						社群內容、買家、商品與店家的檢舉，同一個對象的進行中檢舉合成一個案件。
					</p>
				</div>
			</div>

			<div className="merchant-toolbar">
				<select
					aria-label="案件狀態"
					value={
						CASE_STATE_FILTERS.find(
							(option) =>
								option.state === filters.state &&
								option.awaitingSeller === filters.awaitingSeller,
						)?.key
					}
					onChange={(e) => {
						const picked = CASE_STATE_FILTERS.find(
							(option) => option.key === e.target.value,
						);
						if (!picked) return;
						change({
							state: picked.state,
							awaitingSeller: picked.awaitingSeller,
						});
					}}
				>
					{CASE_STATE_FILTERS.map((option) => (
						<option key={option.key} value={option.key}>
							{option.label}
						</option>
					))}
				</select>
				<select
					aria-label="對象種類"
					value={filters.targetKind}
					onChange={(e) =>
						change({ targetKind: Number(e.target.value) as ReportTargetKind })
					}
				>
					<option value={0}>所有對象</option>
					{TARGET_KIND_OPTIONS.map((kind) => (
						<option key={kind} value={kind}>
							{targetKindText(kind)}
						</option>
					))}
				</select>
				<select
					aria-label="排序"
					value={filters.order}
					onChange={(e) =>
						change({ order: Number(e.target.value) as CaseOrder })
					}
				>
					{CASE_ORDER_OPTIONS.map((option) => (
						<option key={option.order} value={option.order}>
							{option.label}
						</option>
					))}
				</select>
			</div>

			<div className="merchant-table-container">
				<table className="merchant-table">
					<thead>
						<tr>
							{COLUMNS.map((column) => (
								<th key={column}>{column}</th>
							))}
						</tr>
					</thead>
					<tbody>
						{cases.isLoading || cases.error || rows.length === 0 ? (
							<tr>
								<td
									colSpan={COLUMNS.length}
									className="merchant-table-state-cell"
								>
									{renderState()}
								</td>
							</tr>
						) : (
							rows.map((row) => (
								<tr key={row.id}>
									<td>
										<Link
											className="merchant-name"
											href={`/admin/moderation/cases/${row.id}`}
										>
											{row.targetKind}
										</Link>
									</td>
									<td>{row.targetId}</td>
									<td>{row.reportCount}</td>
									<td>{row.severity}</td>
									<td>
										<StatusBadge variant={row.stateVariant}>
											{row.state}
										</StatusBadge>
										{row.awaitingSeller && (
											<StatusBadge variant="warning">等賣家</StatusBadge>
										)}
									</td>
									<td>
										<DeadlineText display={row.due} title={row.dueText} />
									</td>
									<td>
										<span className="merchant-date">{row.createTime}</span>
									</td>
									<td>{row.dwell}</td>
								</tr>
							))
						)}
					</tbody>
				</table>
			</div>

			{(page > 1 || next) && (
				<div className="merchant-pagination">
					<button
						type="button"
						className="btn btn-sm"
						onClick={() => setPageTokens(previousPage)}
						disabled={page <= 1}
					>
						<MaterialSymbol name="keyboard_arrow_left" /> 上一頁
					</button>
					<span className="page-info">第 {page} 頁</span>
					<button
						type="button"
						className="btn btn-sm"
						onClick={() => setPageTokens((t) => nextPage(t, next))}
						disabled={!next}
					>
						下一頁 <MaterialSymbol name="keyboard_arrow_right" />
					</button>
				</div>
			)}
		</div>
	);
}
