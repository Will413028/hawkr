"use client";

import { useQuery } from "@connectrpc/connect-query";
import {
	type Authorization,
	DelegationAdminService,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import type { Capability } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { AdminReference } from "@/components/reference/Reference";
import { Button } from "@/components/UI";
import { READ_CAPABILITIES } from "@/features/delegated-operations/authorization";
import {
	delegationScopeDelta,
	formatClockTime,
} from "@/features/delegated-operations/format";
import {
	authorizationActionText,
	authorizationSourceText,
	capabilityListText,
	capabilityText,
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
	AUTHORIZATION_HISTORY_PAGE_SIZE,
	buildAuthorizationHistoryRequest,
} from "../requests";
import DelegationAuthorizationDialog from "./DelegationAuthorizationDialog";
import DelegationAuthorizationRevokeDialog from "./DelegationAuthorizationRevokeDialog";

const HISTORY_PAGE_SIZE = AUTHORIZATION_HISTORY_PAGE_SIZE;

interface MerchantDelegationAuthorizationPanelProps {
	storeId: string;
	storeName: string;
}

const capabilityList = capabilityListText;

function ScopeChangeCell({
	before,
	after,
	expanded,
	onToggle,
}: {
	before: readonly Capability[];
	after: readonly Capability[];
	expanded: boolean;
	onToggle: () => void;
}) {
	const { added, removed } = delegationScopeDelta(before, after);
	const unchanged = added.length === 0 && removed.length === 0;
	const hidesAnything = before.length > 0 && after.length > 0;
	return (
		<>
			{unchanged ? (
				<div className="adm-scope-delta adm-scope-delta--none">範圍未變更</div>
			) : (
				<>
					{added.length > 0 && (
						<div className="adm-scope-delta adm-scope-delta--added">
							{before.length === 0 ? "首次開通：" : null}＋{" "}
							{capabilityList(added)}
						</div>
					)}
					{removed.length > 0 && (
						<div className="adm-scope-delta adm-scope-delta--removed">
							－ {capabilityList(removed)}
						</div>
					)}
				</>
			)}
			{hidesAnything && (
				<button
					type="button"
					className="adm-audit-detail-trigger adm-scope-full-toggle"
					aria-expanded={expanded}
					onClick={onToggle}
				>
					{expanded ? "收合完整範圍" : "查看完整範圍"}
				</button>
			)}
			{expanded && (
				<dl className="adm-scope-full">
					<div>
						<dt>變更前</dt>
						<dd>{capabilityList(before)}</dd>
					</div>
					<div>
						<dt>變更後</dt>
						<dd>{capabilityList(after)}</dd>
					</div>
				</dl>
			)}
		</>
	);
}

function ineffectiveReason(authorization: Authorization): string {
	if (authorization.revokeTime) {
		return `已於 ${formatClockTime(authorization.revokeTime)} 撤回`;
	}
	if (authorization.effectiveUntil) {
		return `期限至 ${formatClockTime(authorization.effectiveUntil)}`;
	}
	return `生效時間為 ${formatClockTime(authorization.effectiveFrom)}`;
}

export default function MerchantDelegationAuthorizationPanel({
	storeId,
	storeName,
}: MerchantDelegationAuthorizationPanelProps) {
	const queryClient = useQueryClient();
	const [dialogMode, setDialogMode] = useState<"grant" | "update" | null>(null);
	const [revokeOpen, setRevokeOpen] = useState(false);
	const [notice, setNotice] = useState<string | null>(null);
	const [historyTokens, setHistoryTokens] = useState(firstPage);
	const [expandedScopeId, setExpandedScopeId] = useState<string | null>(null);

	const authorizationQuery = useQuery(
		DelegationAdminService.method.getAuthorization,
		{ storeId },
		{ enabled: !!storeId },
	);
	const lookup = authorizationQuery.data;
	const authorization = lookup?.authorization ?? null;

	const historyQuery = useQuery(
		DelegationAdminService.method.listAuthorizationHistory,
		buildAuthorizationHistoryRequest(
			storeId,
			currentToken(historyTokens),
			HISTORY_PAGE_SIZE,
		),
		{ enabled: !!storeId && authorization !== null },
	);

	const catalogQuery = useQuery(
		DelegationAdminService.method.listCapabilities,
		{},
		{ enabled: dialogMode !== null, staleTime: 5 * 60_000 },
	);

	const refresh = () => {
		void invalidateDelegationReads(queryClient);
	};

	if (authorizationQuery.isLoading) {
		return (
			<div className="adm-authorization-panel">
				<div className="adm-operation-preflight-loading" role="status">
					<MaterialSymbol name="progress_activity" />
					<div>
						<strong>正在讀取代行授權設定</strong>
						<span>授權狀態由伺服器判定，畫面不自行推算。</span>
					</div>
				</div>
			</div>
		);
	}

	if (authorizationQuery.isError || !lookup) {
		return (
			<div className="adm-authorization-panel">
				<div className="adm-operation-preflight-blocked" role="alert">
					<MaterialSymbol name="gpp_bad" />
					<div>
						<strong>無法讀取代行授權設定</strong>
						<p>{errorMessage(authorizationQuery.error)}</p>
					</div>
				</div>
				<div className="adm-authorization-actions">
					<Button
						variant="outline"
						onClick={() => void authorizationQuery.refetch()}
					>
						重新讀取
					</Button>
				</div>
			</div>
		);
	}

	const history = historyQuery.data;
	const historyTotal = history?.totalSize ?? 0;
	const historyPage = currentPage(historyTokens);
	const historyTotalPages = Math.max(
		1,
		pageCount(historyTotal, HISTORY_PAGE_SIZE),
	);
	const historyNextToken = history?.nextPageToken ?? "";
	const readCapabilities =
		authorization?.capabilities.filter((capability) =>
			READ_CAPABILITIES.has(capability),
		) ?? [];
	const writeCapabilities =
		authorization?.capabilities.filter(
			(capability) => !READ_CAPABILITIES.has(capability),
		) ?? [];

	return (
		<div className="adm-authorization-panel">
			{notice && (
				<div className="adm-authorization-notice" role="status">
					<MaterialSymbol name="check_circle" />
					<div>{notice}</div>
				</div>
			)}

			{!authorization ? (
				<section className="adm-authorization-empty">
					<MaterialSymbol name="shield_person" />
					<div>
						<strong>尚未開通代行授權</strong>
						<p>
							這家店目前不能被 ADM
							代行。開通後仍需逐次建立工作階段，且每一次操作都會留下稽核紀錄。
						</p>
					</div>
					<Button
						onClick={() => {
							setNotice(null);
							setDialogMode("grant");
						}}
					>
						開通授權
					</Button>
				</section>
			) : (
				<>
					<section className="adm-authorization-summary">
						<div className="adm-authorization-summary-head">
							<span
								className={`adm-authorization-state${authorization.effective ? " is-effective" : ""}`}
							>
								<MaterialSymbol
									name={authorization.effective ? "verified_user" : "gpp_bad"}
								/>
								{authorization.effective ? "授權中" : "目前無效"}
							</span>
							{!authorization.effective && (
								<span className="adm-authorization-state-reason">
									{ineffectiveReason(authorization)}
								</span>
							)}
						</div>

						<dl className="adm-authorization-facts">
							<div>
								<dt>授權依據</dt>
								<dd>
									{authorizationSourceText(authorization.source)}｜
									{authorization.sourceReference}
								</dd>
							</div>
							<div>
								<dt>生效時間</dt>
								<dd>{formatClockTime(authorization.effectiveFrom)}</dd>
							</div>
							<div>
								<dt>到期時間</dt>
								<dd>
									{authorization.effectiveUntil
										? formatClockTime(authorization.effectiveUntil)
										: "無期限"}
								</dd>
							</div>
							<div>
								<dt>核准者</dt>
								<dd>
									<AdminReference
										id={authorization.approvedByAdminId}
										name={authorization.approvedByDisplayName}
									/>{" "}
									· {formatClockTime(authorization.approveTime)}
								</dd>
							</div>
							<div>
								<dt>進行中的代行工作階段</dt>
								<dd>{lookup.activeSessionCount} 個</dd>
							</div>
							{authorization.revokeTime && (
								<div className="adm-authorization-facts__wide">
									<dt>撤回紀錄</dt>
									<dd>
										{formatClockTime(authorization.revokeTime)} 由{" "}
										{authorization.revokedByDisplayName ||
										authorization.revokedByAdminId ? (
											<AdminReference
												id={authorization.revokedByAdminId}
												name={authorization.revokedByDisplayName}
											/>
										) : (
											"—"
										)}{" "}
										撤回：
										{authorization.revokeReason ?? "—"}
									</dd>
								</div>
							)}
						</dl>

						<div className="adm-operation-scope-groups">
							<div className="adm-operation-scope-group">
								<strong>
									<MaterialSymbol name="visibility" />
									可查看
								</strong>
								{readCapabilities.length > 0 ? (
									<div className="adm-operation-scope-list">
										{readCapabilities.map((capability) => (
											<span className="adm-operation-scope" key={capability}>
												{capabilityText(capability)}
											</span>
										))}
									</div>
								) : (
									<span className="adm-operation-scope-empty">
										此授權沒有任何檢視權限
									</span>
								)}
							</div>
							<div className="adm-operation-scope-group adm-operation-scope-group--write">
								<strong>
									<MaterialSymbol name="edit" />
									可變更
								</strong>
								{writeCapabilities.length > 0 ? (
									<div className="adm-operation-scope-list">
										{writeCapabilities.map((capability) => (
											<span className="adm-operation-scope" key={capability}>
												{capabilityText(capability)}
											</span>
										))}
									</div>
								) : (
									<span className="adm-operation-scope-empty">
										此授權沒有內容寫入權限
									</span>
								)}
							</div>
						</div>

						<div className="adm-authorization-actions">
							{authorization.revokeTime ? (
								<Button
									onClick={() => {
										setNotice(null);
										setDialogMode("grant");
									}}
								>
									重新開通
								</Button>
							) : (
								<>
									<Button
										variant="outline"
										onClick={() => {
											setNotice(null);
											setDialogMode("update");
										}}
									>
										調整授權範圍
									</Button>
									<Button
										variant="danger"
										onClick={() => {
											setNotice(null);
											setRevokeOpen(true);
										}}
									>
										撤回授權
									</Button>
								</>
							)}
						</div>
					</section>

					<section
						className="adm-authorization-history"
						aria-labelledby="adm-authorization-history-title"
					>
						<h3 id="adm-authorization-history-title">授權變更歷程</h3>
						<p>
							每店終生一列授權，復權會就地覆寫前一次的撤回欄位——「曾經被撤回過」只在這張表上留得下來。
						</p>
						{historyQuery.isError ? (
							<div className="adm-operation-error" role="alert">
								<MaterialSymbol name="error" />
								<div>{errorMessage(historyQuery.error)}</div>
							</div>
						) : (
							<div className="adm-audit-table-wrap">
								<table className="adm-audit-table">
									<thead>
										<tr>
											<th scope="col">時間</th>
											<th scope="col" className="adm-audit-col-action">
												動作
											</th>
											<th scope="col">操作者</th>

											<th scope="col" className="adm-audit-col-summary">
												範圍變更
											</th>

											<th scope="col" className="adm-audit-col-reason">
												理由
											</th>
										</tr>
									</thead>
									<tbody>
										{historyQuery.isLoading ? (
											<tr>
												<td colSpan={5} className="adm-audit-empty">
													讀取中…
												</td>
											</tr>
										) : history && history.entries.length > 0 ? (
											history.entries.map((entry) => (
												<tr key={entry.id}>
													<td>{formatClockTime(entry.createTime)}</td>
													<td className="adm-audit-col-action">
														<strong>
															{authorizationActionText(entry.action)}
														</strong>
													</td>
													<td>
														<strong>
															<AdminReference
																id={entry.actorAdminId}
																name={entry.actorDisplayName}
															/>
														</strong>
													</td>
													<td className="adm-audit-col-summary">
														<ScopeChangeCell
															before={entry.capabilitiesBefore}
															after={entry.capabilitiesAfter}
															expanded={expandedScopeId === entry.id}
															onToggle={() =>
																setExpandedScopeId((current) =>
																	current === entry.id ? null : entry.id,
																)
															}
														/>
													</td>
													<td className="adm-audit-col-reason">
														{entry.operationReason || "—"}
													</td>
												</tr>
											))
										) : (
											<tr>
												<td colSpan={5} className="adm-audit-empty">
													尚無授權變更紀錄
												</td>
											</tr>
										)}
									</tbody>
								</table>
							</div>
						)}
						{history && historyTotal > HISTORY_PAGE_SIZE && (
							<div className="adm-audit-pagination">
								<span className="adm-audit-page-indicator">
									第 {historyPage} / {historyTotalPages} 頁 · 共 {historyTotal}{" "}
									筆
								</span>
								<div>
									<Button
										variant="outline"
										size="sm"
										disabled={historyPage <= 1}
										onClick={() => setHistoryTokens(previousPage)}
									>
										上一頁
									</Button>
									<Button
										variant="outline"
										size="sm"
										disabled={historyNextToken === ""}
										onClick={() =>
											setHistoryTokens((tokens) =>
												nextPage(tokens, historyNextToken),
											)
										}
									>
										下一頁
									</Button>
								</div>
							</div>
						)}
					</section>
				</>
			)}

			{dialogMode && (
				<DelegationAuthorizationDialog
					mode={dialogMode}
					storeId={storeId}
					storeName={storeName}
					current={authorization}
					catalog={catalogQuery.data}
					catalogLoading={catalogQuery.isLoading || catalogQuery.isFetching}
					catalogError={
						catalogQuery.error
							? {
									title: "目前無法設定代行授權",
									message: errorMessage(catalogQuery.error),
								}
							: undefined
					}
					onRetryCatalog={() => void catalogQuery.refetch()}
					onClose={() => setDialogMode(null)}
					onSaved={(message) => {
						setDialogMode(null);
						setNotice(message);
						setHistoryTokens(firstPage());
						refresh();
					}}
				/>
			)}

			{revokeOpen && authorization && (
				<DelegationAuthorizationRevokeDialog
					storeId={storeId}
					storeName={storeName}
					authorization={authorization}
					activeSessionCount={lookup.activeSessionCount}
					onClose={() => setRevokeOpen(false)}
					onRevoked={(message) => {
						setRevokeOpen(false);
						setNotice(message);
						setHistoryTokens(firstPage());
						refresh();
					}}
				/>
			)}
		</div>
	);
}
