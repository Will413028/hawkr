"use client";

import { useQuery } from "@connectrpc/connect-query";
import type { AuditLog } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { DelegationAdminService } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	type AuditResourceType,
	AuditResult,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { type FormEvent, useState } from "react";
import { Button } from "@/components/UI";
import { formatClockTime } from "@/features/delegated-operations/format";
import {
	auditActionText,
	auditResourceTypeText,
	auditResultText,
	delegatedAuditResourceDisplay,
	reasonText,
	riskBadgeText,
} from "@/features/delegated-operations/labels";
import { errorMessage } from "@/lib/error-text";
import {
	currentPage,
	currentToken,
	firstPage,
	nextPage,
	pageCount,
	previousPage,
} from "@/lib/keyset-pages";
import {
	DELEGATED_AUDIT_RESOURCE_TYPES,
	DELEGATED_AUDIT_RESULTS,
	enumClass,
	isDelegatedNumericId,
} from "../governance";
import {
	AUDIT_PAGE_SIZE,
	buildAuditLogsRequest,
	EMPTY_AUDIT_FILTERS,
} from "../requests";
import AuditDetailDialog from "./AuditDetailDialog";

const PAGE_SIZE = AUDIT_PAGE_SIZE;

interface FilterDraft {
	actorAdminId: string;
	storeId: string;
	resourceType: AuditResourceType | 0;
	result: AuditResult | 0;
	dateFrom: string;
	dateTo: string;
}

const EMPTY_FILTERS: FilterDraft = {
	actorAdminId: "",
	storeId: "",
	resourceType: 0,
	result: 0,
	dateFrom: "",
	dateTo: "",
};

export default function AllAuditLogConsole() {
	const [draft, setDraft] = useState<FilterDraft>(EMPTY_FILTERS);
	const [applied, setApplied] = useState<FilterDraft>(EMPTY_FILTERS);
	const [pageTokens, setPageTokens] = useState(firstPage);
	const [formError, setFormError] = useState("");
	const [selected, setSelected] = useState<AuditLog | null>(null);

	const auditQuery = useQuery(
		DelegationAdminService.method.listAuditLogs,
		buildAuditLogsRequest(
			{
				...EMPTY_AUDIT_FILTERS,
				adminId: applied.actorAdminId,
				storeId: applied.storeId,
				resourceType: applied.resourceType,
				result: applied.result,
				dateFrom: applied.dateFrom,
				dateTo: applied.dateTo,
			},
			currentToken(pageTokens),
			PAGE_SIZE,
		),
	);

	function apply(event: FormEvent) {
		event.preventDefault();
		if (draft.actorAdminId && !isDelegatedNumericId(draft.actorAdminId)) {
			setFormError("管理員 ID 必須是數字。");
			return;
		}
		if (draft.storeId && !isDelegatedNumericId(draft.storeId)) {
			setFormError("店家 ID 必須是數字。");
			return;
		}
		if (draft.dateFrom && draft.dateTo && draft.dateFrom > draft.dateTo) {
			setFormError("起始時間不能晚於結束時間。");
			return;
		}
		setFormError("");
		setApplied(draft);
		setPageTokens(firstPage());
	}

	function reset() {
		setDraft(EMPTY_FILTERS);
		setApplied(EMPTY_FILTERS);
		setFormError("");
		setPageTokens(firstPage());
	}

	const hasFilters = Object.values(applied).some((v) => v !== "" && v !== 0);
	const records = auditQuery.data?.auditLogs ?? [];
	const total = auditQuery.data?.totalSize ?? 0;
	const page = currentPage(pageTokens);
	const totalPages = Math.max(1, pageCount(total, PAGE_SIZE));
	const nextPageToken = auditQuery.data?.nextPageToken ?? "";

	return (
		<div className="adm-audit-console">
			<header className="adm-audit-header">
				<div>
					<h1>跨工作階段代行紀錄</h1>
					<p>
						依店家或操作者回看歷來的代行動作。要看「某一場代行做了什麼」請從
						代行紀錄列表點進該工作階段。
					</p>
				</div>
			</header>

			<div className="adm-audit-main">
				<form className="adm-audit-filters" onSubmit={apply}>
					<div className="adm-operation-field">
						<label htmlFor="adm-all-audit-actor">操作者管理員 ID</label>
						<input
							id="adm-all-audit-actor"
							value={draft.actorAdminId}
							onChange={(e) =>
								setDraft({ ...draft, actorAdminId: e.target.value })
							}
							placeholder="留空＝不限"
							inputMode="numeric"
							autoComplete="off"
						/>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-all-audit-store">店家 ID</label>
						<input
							id="adm-all-audit-store"
							value={draft.storeId}
							onChange={(e) => setDraft({ ...draft, storeId: e.target.value })}
							placeholder="留空＝不限"
							inputMode="numeric"
							autoComplete="off"
						/>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-all-audit-resource">資源</label>
						<select
							id="adm-all-audit-resource"
							value={draft.resourceType}
							onChange={(e) =>
								setDraft({
									...draft,
									resourceType: Number(e.target.value) as AuditResourceType | 0,
								})
							}
						>
							<option value={0}>全部</option>
							{DELEGATED_AUDIT_RESOURCE_TYPES.map((v) => (
								<option key={v} value={v}>
									{auditResourceTypeText(v)}
								</option>
							))}
						</select>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-all-audit-result">結果</label>
						<select
							id="adm-all-audit-result"
							value={draft.result}
							onChange={(e) =>
								setDraft({
									...draft,
									result: Number(e.target.value) as AuditResult | 0,
								})
							}
						>
							<option value={0}>全部</option>
							{DELEGATED_AUDIT_RESULTS.map((v) => (
								<option key={v} value={v}>
									{auditResultText(v)}
								</option>
							))}
						</select>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-all-audit-from">起始時間</label>
						<input
							id="adm-all-audit-from"
							type="datetime-local"
							value={draft.dateFrom}
							onChange={(e) => setDraft({ ...draft, dateFrom: e.target.value })}
						/>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-all-audit-to">結束時間</label>
						<input
							id="adm-all-audit-to"
							type="datetime-local"
							value={draft.dateTo}
							onChange={(e) => setDraft({ ...draft, dateTo: e.target.value })}
						/>
					</div>
					<div className="adm-audit-filter-actions">
						<Button type="submit">套用</Button>
						<Button type="button" variant="outline" onClick={reset}>
							清除
						</Button>
					</div>
					{formError && (
						<p className="adm-operation-error" role="alert">
							{formError}
						</p>
					)}
				</form>

				{auditQuery.isError ? (
					<div className="adm-audit-notice" role="alert">
						{errorMessage(auditQuery.error)}
					</div>
				) : (
					<div className="adm-audit-table-wrap">
						<table className="adm-audit-table">
							<thead>
								<tr>
									<th scope="col">時間</th>
									<th scope="col">操作者</th>
									<th scope="col">店家</th>
									<th scope="col">操作</th>
									<th scope="col">目標資源</th>
									<th scope="col" className="adm-audit-col-reason">
										理由
									</th>
									<th scope="col">結果</th>
								</tr>
							</thead>
							<tbody>
								{records.length === 0 ? (
									<tr>
										<td colSpan={7} className="adm-audit-empty">
											{auditQuery.isLoading
												? "正在載入代行紀錄…"
												: hasFilters
													? "目前的篩選條件沒有符合的代行紀錄。"
													: "平台上還沒有任何代行操作紀錄。"}
										</td>
									</tr>
								) : (
									records.map((entry) => (
										<tr key={entry.id}>
											<td>{formatClockTime(entry.createTime)}</td>
											<td>
												<strong>{entry.actor?.displayName}</strong>
												<span>{entry.actor?.adminId}</span>
											</td>
											<td>
												<strong>{entry.target?.storeName}</strong>
												<span>{entry.target?.storeId}</span>
											</td>
											<td>
												<strong>{auditActionText(entry.action)}</strong>
												{riskBadgeText(entry.riskLevel) !== undefined && (
													<span className="adm-audit-risk adm-audit-risk--high">
														{riskBadgeText(entry.riskLevel)}
													</span>
												)}
											</td>
											<td>
												<strong>{delegatedAuditResourceDisplay(entry)}</strong>
												<span>{auditResourceTypeText(entry.resourceType)}</span>
											</td>
											<td className="adm-audit-col-reason">
												<span>{reasonText(entry.reason)}</span>
												<span>{entry.caseReference}</span>
											</td>
											<td>
												<span
													className={`adm-audit-result adm-audit-result--${enumClass(AuditResult, entry.result)}`}
												>
													{auditResultText(entry.result)}
												</span>
												<button
													type="button"
													className="adm-audit-detail-trigger"
													onClick={() => setSelected(entry)}
												>
													查看前後差異
												</button>
											</td>
										</tr>
									))
								)}
							</tbody>
						</table>
					</div>
				)}

				{total > 0 && (
					<nav className="adm-audit-pager" aria-label="分頁">
						<Button
							type="button"
							variant="outline"
							disabled={page <= 1}
							onClick={() => setPageTokens(previousPage)}
						>
							上一頁
						</Button>
						<span>
							第 {page} / {totalPages} 頁（共 {total} 筆）
						</span>
						<Button
							type="button"
							variant="outline"
							disabled={nextPageToken === ""}
							onClick={() =>
								setPageTokens((tokens) => nextPage(tokens, nextPageToken))
							}
						>
							下一頁
						</Button>
					</nav>
				)}
			</div>

			{selected && (
				<AuditDetailDialog
					entry={selected}
					auditRetentionDays={null}
					onClose={() => setSelected(null)}
				/>
			)}
		</div>
	);
}
