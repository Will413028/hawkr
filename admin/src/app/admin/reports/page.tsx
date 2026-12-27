"use client";

import { timestampDate } from "@bufbuild/protobuf/wkt";
import { useQuery } from "@connectrpc/connect-query";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import type { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import type { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import type { ViolationSeverity } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { violationSeverityText } from "@/app/admin/merchants/[id]/measure";
import { VIOLATION_SEVERITY_OPTIONS } from "@/app/admin/merchants/[id]/violation-measure";
import { DeadlineText, StatusBadge } from "@/components/UI";
import { connectErrorText } from "@/lib/error-text";
import { formatDateTimeShort } from "@/lib/format";
import {
	currentPage,
	currentToken,
	EMPTY_PAGE_TEXT,
	firstPage,
	nextPage,
	previousPage,
} from "@/lib/keyset-pages";
import { policyCategoryText } from "@/lib/policy-category";
import { LIST_REFRESH_MS, useNow } from "@/lib/use-now";
import { reportMarkText } from "../moderation/case-actions";
import {
	CASE_LIST_TABS,
	type CaseFilters,
	caseHref,
	caseListHref,
	caseListQuery,
	caseRow,
	categoriesText,
	listCasesRequest,
	listReportsRequest,
	parseCaseList,
	REPORT_CATEGORY_OPTIONS,
	targetText,
} from "../moderation/case-list";
import {
	reportOutcomeText,
	TARGET_KIND_OPTIONS,
	targetKindText,
} from "../moderation/moderation-text";
import "@/styles/pages/MerchantManagement.css";

const CASE_COLUMNS = [
	"對象",
	"類別",
	"嚴重度",
	"檢舉數",
	"期限",
	"狀態",
] as const;

const REPORT_COLUMNS = ["對象", "類別", "標記", "結果", "檢舉時間"] as const;

export default function ReportsAdminPage() {
	const router = useRouter();
	const { filters, pageTokens } = parseCaseList(useSearchParams());
	const now = useNow(LIST_REFRESH_MS);
	const reportsTab = filters.tab === "reports";
	const cases = useQuery(
		ModerationAdminService.method.listCases,
		listCasesRequest(filters, currentToken(pageTokens)),
		{ enabled: !reportsTab },
	);
	const reports = useQuery(
		ModerationAdminService.method.listReports,
		listReportsRequest(filters, currentToken(pageTokens)),
		{ enabled: reportsTab },
	);
	const list = reportsTab ? reports : cases;
	const columns = reportsTab ? REPORT_COLUMNS : CASE_COLUMNS;
	const count = reportsTab
		? (reports.data?.reports.length ?? 0)
		: (cases.data?.cases.length ?? 0);
	const next = list.data?.nextPageToken ?? "";
	const page = currentPage(pageTokens);
	const listQuery = caseListQuery(filters, pageTokens);

	const go = (query: string) => router.replace(caseListHref(query));
	const change = (patch: Partial<CaseFilters>) =>
		go(caseListQuery({ ...filters, ...patch }, firstPage()));

	const renderState = () => {
		if (list.isLoading) {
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
		if (list.error) {
			return (
				<div className="merchant-table-state" role="alert">
					<MaterialSymbol name="error" />
					<p>
						{connectErrorText(
							list.error,
							reportsTab ? "檢舉讀取失敗" : "案件讀取失敗",
						)}
					</p>
					<button
						type="button"
						className="btn btn-sm"
						onClick={() => void list.refetch()}
					>
						重試
					</button>
				</div>
			);
		}
		return (
			<div className="merchant-table-state">
				<MaterialSymbol name="check_circle" />
				<p>
					{page > 1
						? EMPTY_PAGE_TEXT
						: reportsTab
							? "沒有符合條件的檢舉"
							: "沒有符合條件的案件"}
				</p>
			</div>
		);
	};

	const caseRows = () =>
		(cases.data?.cases ?? []).map((kase) => {
			const row = caseRow(kase, now);
			return (
				<tr key={row.id}>
					<td>
						<Link className="merchant-name" href={caseHref(row.id, listQuery)}>
							{row.target}
						</Link>
					</td>
					<td>{row.categories}</td>
					<td>{row.severity}</td>
					<td>{row.reportCount}</td>
					<td>
						<DeadlineText display={row.due} title={row.dueText} />
					</td>
					<td>
						<StatusBadge variant={row.stateVariant}>{row.state}</StatusBadge>
						{row.awaitingSeller && (
							<StatusBadge variant="warning">等賣家</StatusBadge>
						)}
					</td>
				</tr>
			);
		});

	const reportRows = () =>
		(reports.data?.reports ?? []).map((report) => (
			<tr key={report.id}>
				<td>
					<Link
						className="merchant-name"
						href={caseHref(report.caseId, listQuery, report.id)}
					>
						{targetText(report.target?.kind ?? 0, report)}
					</Link>
				</td>
				<td>{categoriesText(report.categories)}</td>
				<td>{report.mark === undefined ? "-" : reportMarkText(report.mark)}</td>
				<td>{reportOutcomeText(report.outcome)}</td>
				<td>
					<span className="merchant-date">
						{report.createTime
							? formatDateTimeShort(timestampDate(report.createTime))
							: "-"}
					</span>
				</td>
			</tr>
		));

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
				<div className="merchant-filter-tabs">
					{CASE_LIST_TABS.map((tab) => (
						<button
							key={tab.key}
							type="button"
							className={`filter-tab ${filters.tab === tab.key ? "active" : ""}`}
							aria-pressed={filters.tab === tab.key}
							onClick={() => change({ tab: tab.key })}
						>
							{tab.label}
						</button>
					))}
				</div>
			</div>

			<div className="merchant-toolbar">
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
					aria-label="類別"
					value={filters.category}
					onChange={(e) =>
						change({ category: Number(e.target.value) as PolicyCategory })
					}
				>
					<option value={0}>所有類別</option>
					{REPORT_CATEGORY_OPTIONS.map((category) => (
						<option key={category} value={category}>
							{policyCategoryText(category)}
						</option>
					))}
				</select>
				{!reportsTab && (
					<select
						aria-label="嚴重度"
						value={filters.severity}
						onChange={(e) =>
							change({ severity: Number(e.target.value) as ViolationSeverity })
						}
					>
						<option value={0}>所有嚴重度</option>
						{VIOLATION_SEVERITY_OPTIONS.map((severity) => (
							<option key={severity} value={severity}>
								{violationSeverityText(severity)}
							</option>
						))}
					</select>
				)}
				{filters.tab === "open" && (
					<label
						style={{
							display: "inline-flex",
							alignItems: "center",
							gap: 8,
							minHeight: 44,
						}}
					>
						<input
							type="checkbox"
							checked={filters.awaitingSeller}
							onChange={(e) => change({ awaitingSeller: e.target.checked })}
						/>
						<span>等賣家回覆</span>
					</label>
				)}
			</div>

			<div className="merchant-table-container">
				<table className="merchant-table">
					<thead>
						<tr>
							{columns.map((column) => (
								<th key={column}>{column}</th>
							))}
						</tr>
					</thead>
					<tbody>
						{list.isLoading || list.error || count === 0 ? (
							<tr>
								<td
									colSpan={columns.length}
									className="merchant-table-state-cell"
								>
									{renderState()}
								</td>
							</tr>
						) : reportsTab ? (
							reportRows()
						) : (
							caseRows()
						)}
					</tbody>
				</table>
			</div>

			{(page > 1 || next) && (
				<div className="merchant-pagination">
					<button
						type="button"
						className="btn btn-sm"
						onClick={() => go(caseListQuery(filters, previousPage(pageTokens)))}
						disabled={page <= 1}
					>
						<MaterialSymbol name="keyboard_arrow_left" /> 上一頁
					</button>
					<span className="page-info">第 {page} 頁</span>
					<button
						type="button"
						className="btn btn-sm"
						onClick={() =>
							go(caseListQuery(filters, nextPage(pageTokens, next)))
						}
						disabled={!next}
					>
						下一頁 <MaterialSymbol name="keyboard_arrow_right" />
					</button>
				</div>
			)}
		</div>
	);
}
