"use client";

import { useQuery } from "@connectrpc/connect-query";
import {
	type AuditLog,
	DelegationAdminService,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	type AuditAction,
	type AuditResourceType,
	AuditResult,
	DelegationStatus,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useQueryClient } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Button, StatCard } from "@/components/UI";
import {
	auditConfirmationText,
	formatClockTime,
	sessionDurationText,
	sessionEndText,
	sessionRevokedByText,
} from "@/features/delegated-operations/format";
import {
	auditActionText,
	auditDiffSummaryEmptyText,
	auditResourceTypeText,
	auditResultText,
	delegatedAuditResourceDisplay,
	reasonText,
	riskBadgeText,
	sessionStatusText,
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
import { invalidateDelegationReads } from "../client";
import {
	DELEGATED_AUDIT_RESOURCE_TYPES,
	DELEGATED_AUDIT_RESULTS,
	delegatedAuditActionGroups,
	enumClass,
} from "../governance";
import { AUDIT_PAGE_SIZE, buildAuditLogsRequest } from "../requests";
import AuditDetailDialog from "./AuditDetailDialog";
import CopyIconButton from "./CopyIconButton";
import SessionRevokeDialog from "./SessionRevokeDialog";

const PAGE_SIZE = AUDIT_PAGE_SIZE;

function changeSummaryOf(entry: AuditLog): string {
	if (entry.changedFields.length > 0) {
		return entry.changedFields
			.map(
				(field) =>
					`${field.label} ${field.before || "—"} → ${field.after || "—"}`,
			)
			.join("；");
	}
	return auditDiffSummaryEmptyText(entry.result);
}

interface SessionAuditConsoleProps {
	sessionId: string;
}

export default function SessionAuditConsole({
	sessionId,
}: SessionAuditConsoleProps) {
	const queryClient = useQueryClient();
	const [pageTokens, setPageTokens] = useState(firstPage);
	const [action, setAction] = useState<AuditAction | 0>(0);
	const [resourceType, setResourceType] = useState<AuditResourceType | 0>(0);
	const [result, setResult] = useState<AuditResult | 0>(0);
	const [dateFrom, setDateFrom] = useState("");
	const [dateTo, setDateTo] = useState("");
	const [selectedId, setSelectedId] = useState<string | null>(null);
	const [revokeOpen, setRevokeOpen] = useState(false);
	const [revokeNotice, setRevokeNotice] = useState<string | null>(null);

	const reportQuery = useQuery(
		DelegationAdminService.method.getSessionSummary,
		{ sessionId },
	);

	const failedCountQuery = useQuery(
		DelegationAdminService.method.listAuditLogs,
		buildAuditLogsRequest({ sessionId, result: AuditResult.FAILED }, "", 1),
	);

	const auditQuery = useQuery(
		DelegationAdminService.method.listAuditLogs,
		buildAuditLogsRequest(
			{ sessionId, action, resourceType, result, dateFrom, dateTo },
			currentToken(pageTokens),
			PAGE_SIZE,
		),
	);

	const report = reportQuery.data?.summary ?? null;
	const session = report?.session;
	const failedCount = failedCountQuery.data?.totalSize ?? null;
	const records = auditQuery.data?.auditLogs ?? [];
	const total = auditQuery.data?.totalSize ?? 0;
	const page = currentPage(pageTokens);
	const totalPages = Math.max(1, pageCount(total, PAGE_SIZE));
	const nextPageToken = auditQuery.data?.nextPageToken ?? "";
	const selected = useMemo(
		() => records.find((entry) => entry.id === selectedId) ?? null,
		[records, selectedId],
	);
	const actionGroups = useMemo(() => delegatedAuditActionGroups(), []);
	const hasFilters =
		action !== 0 ||
		resourceType !== 0 ||
		result !== 0 ||
		dateFrom !== "" ||
		dateTo !== "";

	const resetFilters = () => {
		setAction(0);
		setResourceType(0);
		setResult(0);
		setDateFrom("");
		setDateTo("");
		setPageTokens(firstPage());
	};

	if (reportQuery.isError) {
		return (
			<div className="adm-audit-console">
				<div className="adm-operation-preflight-blocked" role="alert">
					<MaterialSymbol name="gpp_bad" />
					<div>
						<strong>無法載入這個代行工作階段</strong>
						<p>{errorMessage(reportQuery.error)}</p>
					</div>
				</div>
			</div>
		);
	}

	return (
		<div className="adm-audit-console">
			<header className="adm-audit-header">
				<div>
					<h1>代行紀錄</h1>
					<p>本次工作階段的操作、理由與資料差異</p>
				</div>
				<div className="adm-audit-header-actions">
					{session && (
						<span
							className={`adm-audit-status adm-audit-status--${enumClass(DelegationStatus, session.status)}`}
						>
							{sessionStatusText(session.status)}
						</span>
					)}
					<Button
						variant="outline"
						type="button"
						disabled={!session || session.status === DelegationStatus.REVOKED}
						onClick={() => setRevokeOpen(true)}
					>
						撤銷工作階段
					</Button>
				</div>
			</header>

			{revokeNotice && (
				<div className="adm-audit-notice" role="status">
					<MaterialSymbol name="verified_user" />
					{revokeNotice}
				</div>
			)}

			<section className="adm-audit-summary-cards" aria-label="工作階段摘要">
				<StatCard
					label="工作階段代號"
					value={session?.displayCode ?? "—"}
					icon="fingerprint"
					valueAction={
						session ? (
							<CopyIconButton
								value={session.displayCode}
								label="工作階段代號"
							/>
						) : null
					}
				/>
				<StatCard
					label="開始時間"
					value={session ? formatClockTime(session.issueTime) : "—"}
					icon="schedule"
				/>
				<StatCard
					label="成功操作"
					value={report ? `${report.operationCount} 項` : "—"}
					icon="checklist"
				/>
				<StatCard
					label="風險操作（成功）"
					value={report ? `${report.riskOperationCount} 項` : "—"}
					icon="crisis_alert"
					variant={
						report && report.riskOperationCount > 0 ? "danger" : "default"
					}
				/>
			</section>

			<p className="adm-audit-summary-note">
				這兩個計數只含<strong>已成功</strong>
				的紀錄；失敗與結果未確認不計入，見下方「操作結果」。
			</p>

			{report && session && (
				<section className="adm-audit-close-summary" aria-label="結束摘要">
					<h2>工作階段摘要</h2>
					<ul className="adm-audit-close-rows">
						<li className="adm-audit-close-rows__wide">
							<MaterialSymbol name="tag" />
							<span>工作階段 ID</span>
							<strong>
								{session.id}
								<CopyIconButton value={session.id} label="工作階段 ID" />
							</strong>
						</li>
						<li>
							<MaterialSymbol name="schedule" />
							<span>工作時長</span>

							<strong>
								{sessionDurationText(
									report.durationSeconds,
									session.endTime,
									session.status,
								)}
							</strong>
						</li>

						<li className="adm-audit-close-rows__wide">
							<MaterialSymbol name="menu" />
							<span>操作結果</span>
							<strong>
								{failedCount === null
									? `成功 ${report.operationCount} 項（失敗筆數讀取中）`
									: `成功 ${report.operationCount} · 失敗 ${failedCount} · 結果未確認 ${report.pendingAuditCount}（共 ${report.operationCount + failedCount + report.pendingAuditCount} 筆紀錄）`}
							</strong>
						</li>
						<li>
							<MaterialSymbol name="verified_user" />
							<span>稽核狀態</span>

							<strong
								className={
									report.pendingAuditCount > 0 ? "is-pending" : undefined
								}
							>
								{auditConfirmationText(report, failedCount)}
							</strong>
						</li>
						<li>
							<MaterialSymbol name="assignment" />
							<span>代行原因</span>

							<strong>
								{reasonText(session.reason)} · 案件編號 {session.caseReference}
							</strong>
						</li>
						<li>
							<MaterialSymbol name="event_available" />
							<span>結束時間</span>

							<strong>{sessionEndText(session.endTime, session.status)}</strong>
						</li>
					</ul>

					{session.revokeTime && (
						<div className="adm-audit-revocation">
							<MaterialSymbol name="cancel" />
							<div>
								<strong>撤銷紀錄</strong>

								<p className="adm-audit-revocation__meta">
									{sessionRevokedByText(
										session.revokeTime,
										session.revokedByDisplayName,
										session.revokedByAdminId,
									)}
								</p>
								<p className="adm-audit-revocation__reason">
									{session.revokeReason ?? "未記錄撤銷理由"}
								</p>
							</div>
						</div>
					)}

					<div
						className={`adm-audit-safety${
							report.fulfillmentActionCount + report.financeActionCount > 0
								? " adm-audit-safety--breached"
								: ""
						}`}
					>
						<MaterialSymbol name="shield_lock" />
						{report.fulfillmentActionCount + report.financeActionCount === 0 ? (
							<span>未執行任何出貨或財務操作</span>
						) : (
							<span>
								偵測到 {report.fulfillmentActionCount} 筆履約與{" "}
								{report.financeActionCount} 筆財務操作 ——
								代行不應具備這些能力，請立即上報。
							</span>
						)}
					</div>
					<p className="adm-audit-retention">
						依平台稽核政策保留 {report.auditRetentionDays} 天
					</p>
				</section>
			)}

			<div className="adm-audit-main">
				<section className="adm-audit-filters" aria-label="稽核紀錄篩選">
					<div className="adm-operation-field">
						<label htmlFor="adm-audit-action">操作類型</label>
						<select
							id="adm-audit-action"
							value={action}
							onChange={(event) => {
								setAction(Number(event.target.value) as AuditAction | 0);
								setPageTokens(firstPage());
							}}
						>
							<option value={0}>全部</option>
							{actionGroups.map((group) => (
								<optgroup
									key={group.resourceType ?? "other"}
									label={
										group.resourceType === null
											? "其他"
											: auditResourceTypeText(group.resourceType)
									}
								>
									{group.actions.map((value) => (
										<option key={value} value={value}>
											{auditActionText(value)}
										</option>
									))}
								</optgroup>
							))}
						</select>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-audit-resource">資源</label>
						<select
							id="adm-audit-resource"
							value={resourceType}
							onChange={(event) => {
								setResourceType(
									Number(event.target.value) as AuditResourceType | 0,
								);
								setPageTokens(firstPage());
							}}
						>
							<option value={0}>全部</option>
							{DELEGATED_AUDIT_RESOURCE_TYPES.map((value) => (
								<option key={value} value={value}>
									{auditResourceTypeText(value)}
								</option>
							))}
						</select>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-audit-result">結果</label>
						<select
							id="adm-audit-result"
							value={result}
							onChange={(event) => {
								setResult(Number(event.target.value) as AuditResult | 0);
								setPageTokens(firstPage());
							}}
						>
							<option value={0}>全部</option>
							{DELEGATED_AUDIT_RESULTS.map((value) => (
								<option key={value} value={value}>
									{auditResultText(value)}
								</option>
							))}
						</select>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-audit-date-from">起始時間</label>
						<input
							id="adm-audit-date-from"
							type="datetime-local"
							value={dateFrom}
							onChange={(event) => {
								setDateFrom(event.target.value);
								setPageTokens(firstPage());
							}}
						/>
					</div>
					<div className="adm-operation-field">
						<label htmlFor="adm-audit-date-to">結束時間</label>
						<input
							id="adm-audit-date-to"
							type="datetime-local"
							value={dateTo}
							onChange={(event) => {
								setDateTo(event.target.value);
								setPageTokens(firstPage());
							}}
						/>
					</div>
					<Button
						variant="outline"
						type="button"
						onClick={resetFilters}
						disabled={!hasFilters}
					>
						重設
					</Button>
				</section>

				{auditQuery.isError ? (
					<div className="adm-operation-error" role="alert">
						<MaterialSymbol name="error" />
						<div>{errorMessage(auditQuery.error)}</div>
					</div>
				) : (
					<div className="adm-audit-table-wrap">
						<table className="adm-audit-table">
							<thead>
								<tr>
									<th scope="col">時間</th>
									<th scope="col">操作</th>
									<th scope="col">目標資源</th>

									<th scope="col" className="adm-audit-col-reason">
										理由
									</th>

									<th scope="col" className="adm-audit-col-summary">
										變更摘要
									</th>
									<th scope="col">結果</th>
								</tr>
							</thead>
							<tbody>
								{records.length === 0 ? (
									<tr>
										<td colSpan={6} className="adm-audit-empty">
											{auditQuery.isLoading
												? "正在載入代行紀錄…"
												: hasFilters
													? "目前的篩選條件沒有符合的代行紀錄。"
													: "這個工作階段還沒有任何代行操作。"}
										</td>
									</tr>
								) : (
									records.map((entry) => (
										<tr
											key={entry.id}
											className={entry.id === selectedId ? "is-selected" : ""}
										>
											<td>{formatClockTime(entry.createTime)}</td>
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
												{reasonText(entry.reason)}
											</td>
											<td className="adm-audit-col-summary">
												{changeSummaryOf(entry)}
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
													onClick={() => setSelectedId(entry.id)}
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
					<div className="adm-audit-pagination">
						<span>
							顯示第 {(page - 1) * PAGE_SIZE + 1} 至{" "}
							{(page - 1) * PAGE_SIZE + records.length} 筆，
							{hasFilters
								? `符合篩選條件的共 ${total} 筆`
								: `共 ${total} 筆紀錄（含成功、失敗與結果未確認）`}
						</span>
						<div>
							<Button
								variant="outline"
								type="button"
								disabled={page <= 1}
								onClick={() => setPageTokens(previousPage)}
							>
								上一頁
							</Button>
							<span className="adm-audit-page-indicator">
								{page} / {totalPages}
							</span>
							<Button
								variant="outline"
								type="button"
								disabled={nextPageToken === ""}
								onClick={() =>
									setPageTokens((tokens) => nextPage(tokens, nextPageToken))
								}
							>
								下一頁
							</Button>
						</div>
					</div>
				)}
			</div>

			{selected && (
				<AuditDetailDialog
					entry={selected}
					auditRetentionDays={report?.auditRetentionDays ?? null}
					onClose={() => setSelectedId(null)}
				/>
			)}

			{revokeOpen && session && (
				<SessionRevokeDialog
					session={session}
					onClose={() => setRevokeOpen(false)}
					onRevoked={() => {
						setRevokeOpen(false);
						setRevokeNotice(
							"已撤銷這個代行工作階段，工作區的後續操作都會被拒絕。",
						);
						void invalidateDelegationReads(queryClient);
					}}
				/>
			)}
		</div>
	);
}
