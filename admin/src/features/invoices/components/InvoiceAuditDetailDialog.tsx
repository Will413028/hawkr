"use client";

import { Dialog } from "@/components/UI";
import CopyIconButton from "@/features/delegated-operations/components/CopyIconButton";
import { auditChangeSummary } from "@/features/invoices/audit-logs";
import type { InvoiceAuditLogItem } from "@/features/invoices/types";
import { codeLabel, INVOICE_OPERATION_TYPE_LABEL } from "@/lib/codemeta";
import { formatDateTime } from "@/lib/format";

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

export default function InvoiceAuditDetailDialog({
	entry,
	onClose,
}: {
	entry: InvoiceAuditLogItem;
	onClose: () => void;
}) {
	return (
		<Dialog
			variant="operation"
			size="audit"
			title="稽核內容"
			titleIcon="find_in_page"
			description={codeLabel(INVOICE_OPERATION_TYPE_LABEL, entry.operationType)}
			closeLabel="關閉稽核內容"
			onClose={onClose}
		>
			<div className="adm-audit-changed">
				<h3>變更前後內容（系統紀錄，已於寫入時遮罩）</h3>
				<p className="adm-audit-detail-placeholder">
					{auditChangeSummary(entry.result, entry.beforeJson, entry.afterJson)}
				</p>
				<details className="invoice-details">
					<summary>展開變更前內容</summary>
					<pre className="adm-json-pre">{entry.beforeJson || "（無）"}</pre>
				</details>
				<details className="invoice-details">
					<summary>展開變更後內容</summary>
					<pre className="adm-json-pre">{entry.afterJson || "（無）"}</pre>
				</details>
			</div>

			<DetailRow label="操作">
				<strong>
					{codeLabel(INVOICE_OPERATION_TYPE_LABEL, entry.operationType)}
				</strong>
				<span className="adm-audit-detail-sub">{entry.operationType}</span>
			</DetailRow>
			<DetailRow label="結果">
				<span
					className={`adm-audit-result adm-audit-result--${entry.result === "FAILED" ? "failed" : "succeeded"}`}
				>
					{entry.result || "—"}
				</span>
			</DetailRow>
			<DetailRow label="目標資源">
				<strong>{entry.targetId || "—"}</strong>

				<span className="adm-audit-detail-sub">{entry.targetKind || "—"}</span>
			</DetailRow>
			<DetailRow label="操作者">
				<strong>{entry.actorDisplayName || "—"}</strong>
				<span className="adm-audit-detail-sub">
					account_id · {entry.actorAccountId || "—"}
				</span>
			</DetailRow>
			<DetailRow label="理由">
				<span>{entry.reason || "—"}</span>
			</DetailRow>
			<DetailRow label="請求編號">
				{entry.requestId ? (
					<span className="adm-audit-copyable">
						<code>{entry.requestId}</code>
						<CopyIconButton value={entry.requestId} label="請求編號" />
					</span>
				) : (
					<span className="adm-audit-detail-empty">—</span>
				)}
			</DetailRow>

			<DetailRow label="條款版本">
				<span>{entry.termsVersion || "此操作不涉及條款"}</span>
			</DetailRow>
			<DetailRow label="紀錄時間">
				<span>{formatDateTime(entry.occurredAt)}</span>
				<span className="adm-audit-detail-sub">
					Audit Log ID · {entry.auditLogId || "—"}
				</span>
			</DetailRow>
		</Dialog>
	);
}
