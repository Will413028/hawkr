"use client";

import type { AuditLog } from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import {
	AccountReference,
	AdminReference,
	StoreReference,
} from "@/components/reference/Reference";
import { Dialog } from "@/components/UI";
import CopyIconButton from "@/components/UI/CopyIconButton";
import { formatClockTime } from "@/features/delegated-operations/format";
import {
	auditActionText,
	auditNoDiffNoticeText,
	auditOriginText,
	auditResourceTypeText,
	auditResultText,
	capabilityText,
	reasonText,
	riskLevelText,
} from "@/features/delegated-operations/labels";
import { enumClass } from "../governance";
import { AuditResourceName } from "./AuditResourceName";

interface AuditDetailDialogProps {
	entry: AuditLog;

	auditRetentionDays: number | null;
	onClose: () => void;
}

function CopyableValue({ value, label }: { value: string; label: string }) {
	if (!value) return <span className="adm-audit-detail-empty">—</span>;
	return (
		<span className="adm-audit-copyable">
			<code>{value}</code>
			<CopyIconButton value={value} label={label} />
		</span>
	);
}

function DetailRow({
	label,
	children,
}: {
	label: string;
	children: React.ReactNode;
}) {
	return (
		<div className="adm-audit-detail-row">
			<span className="adm-audit-detail-label">{label}</span>
			<div className="adm-audit-detail-value">{children}</div>
		</div>
	);
}

export default function AuditDetailDialog({
	entry,
	auditRetentionDays,
	onClose,
}: AuditDetailDialogProps) {
	return (
		<Dialog
			variant="operation"
			size="audit"
			title="稽核內容"
			titleIcon="find_in_page"
			description={auditActionText(entry.action)}
			closeLabel="關閉稽核內容"
			onClose={onClose}
		>
			<div className="adm-audit-changed">
				<h3>變更內容（系統紀錄）</h3>
				{entry.changedFields.length === 0 ? (
					<p className="adm-audit-detail-placeholder">
						{auditNoDiffNoticeText(entry.result)}
					</p>
				) : (
					<table className="adm-audit-changed-table">
						<thead>
							<tr>
								<th scope="col">欄位</th>
								<th scope="col">變更前</th>
								<th scope="col">變更後</th>
							</tr>
						</thead>
						<tbody>
							{entry.changedFields.map((field) => (
								<tr key={field.field}>
									<th scope="row">{field.label}</th>
									{field.before || field.after ? (
										<>
											<td>{field.before || "—"}</td>
											<td>{field.after || "—"}</td>
										</>
									) : (
										<td colSpan={2}>已變更，未記錄內容</td>
									)}
								</tr>
							))}
						</tbody>
					</table>
				)}
			</div>

			<DetailRow label="操作">
				<strong>{auditActionText(entry.action)}</strong>
				<span className="adm-audit-detail-sub">
					{AuditAction[entry.action]}
				</span>
			</DetailRow>
			<DetailRow label="結果">
				<span
					className={`adm-audit-result adm-audit-result--${enumClass(AuditResult, entry.result)}`}
				>
					{auditResultText(entry.result)}
				</span>
				{entry.failureReason && (
					<span className="adm-audit-detail-sub">{entry.failureReason}</span>
				)}
			</DetailRow>
			<DetailRow label="風險等級">
				<span
					className={`adm-audit-risk adm-audit-risk--${enumClass(RiskLevel, entry.riskLevel)}`}
				>
					{riskLevelText(entry.riskLevel)}
				</span>
			</DetailRow>
			<DetailRow label="操作者（Actor）">
				<strong>
					<AdminReference
						id={entry.actor?.adminId}
						name={entry.actor?.displayName}
					/>
					（ADM）
				</strong>
			</DetailRow>
			<DetailRow label="目標店家（Target）">
				<strong>
					<StoreReference
						id={entry.target?.storeId}
						name={entry.target?.storeName}
						href={null}
					/>
				</strong>
				<span className="adm-audit-detail-sub">
					帳號 · <AccountReference id={entry.target?.sellerAccountId} />
				</span>
			</DetailRow>
			<DetailRow label="目標資源">
				<strong>
					<AuditResourceName entry={entry} />
				</strong>
				<span className="adm-audit-detail-sub">
					{auditResourceTypeText(entry.resourceType)}
					{entry.resourceId &&
					entry.resourceType !== AuditResourceType.STOREFRONT
						? ` · ${entry.resourceId}`
						: ""}
				</span>
				{(entry.resourceVersionBefore !== undefined ||
					entry.resourceVersionAfter !== undefined) && (
					<span className="adm-audit-detail-sub">
						版本 {entry.resourceVersionBefore?.toString() ?? "—"} →{" "}
						{entry.resourceVersionAfter?.toString() ?? "—"}
					</span>
				)}
			</DetailRow>
			<DetailRow label="操作能力（Capability）">
				{entry.capability === Capability.UNSPECIFIED ? (
					<span className="adm-audit-detail-empty">—</span>
				) : (
					<CopyableValue
						value={capabilityText(entry.capability)}
						label="操作能力"
					/>
				)}
			</DetailRow>
			<DetailRow label="代行原因">
				<span>{reasonText(entry.reason)}</span>
				<span className="adm-audit-detail-sub">
					案件編號 · {entry.caseReference}
				</span>
			</DetailRow>
			<DetailRow label="關聯 ID（Correlation ID）">
				<CopyableValue value={entry.correlationId} label="關聯 ID" />
			</DetailRow>
			<DetailRow label="請求 ID（Request ID）">
				<CopyableValue value={entry.requestId} label="請求 ID" />
			</DetailRow>
			<DetailRow label="裝置">
				<span className="adm-audit-detail-ua">{entry.userAgent || "—"}</span>
				<span className="adm-audit-detail-sub">
					來源 · {auditOriginText(entry.origin)}
				</span>
			</DetailRow>
			<DetailRow label="保留原則">
				<span>
					{auditRetentionDays === null
						? "—"
						: `依平台稽核政策保留 ${auditRetentionDays} 天`}
				</span>
			</DetailRow>
			<DetailRow label="紀錄時間">
				<span>{formatClockTime(entry.createTime)}</span>
				<span className="adm-audit-detail-sub">Audit Log ID · {entry.id}</span>
			</DetailRow>
		</Dialog>
	);
}
