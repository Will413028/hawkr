import { formatDateTime } from "@/lib/format";
import type { DelegatedSessionStatus } from "./governance";
import { DELEGATED_SESSION_STATUS_LABELS } from "./labels";

export function formatClockTime(iso: string | null): string {
	if (!iso) return "—";
	return formatDateTime(iso);
}

export function localInputToUtcInstant(local: string): string {
	if (!local) return "";
	const parsed = new Date(local);
	return Number.isNaN(parsed.getTime())
		? ""
		: parsed.toISOString().replace(/\.\d{3}Z$/u, "Z");
}

export function auditConfirmationText(
	counts: {
		operationCount: number;
		pendingAuditCount: number;
	},
	failedCount: number | null,
): string {
	if (counts.pendingAuditCount > 0) {
		return `${counts.pendingAuditCount} 筆結果未確認`;
	}
	if (counts.operationCount > 0) return "所有結果均已確認";
	if (failedCount === null) return "正在確認稽核紀錄";
	return failedCount > 0 ? "所有結果均已確認" : "本次沒有任何操作紀錄";
}

export function sessionEndText(
	endedAt: string | null,
	status: DelegatedSessionStatus,
): string {
	if (endedAt) return formatClockTime(endedAt);
	if (status === "active") return "尚未結束";
	return `${DELEGATED_SESSION_STATUS_LABELS[status]}（未記錄時刻）`;
}

export function sessionRevokedByText(
	revokedAt: string,
	revokedByAdminDisplayName: string | null,
	revokedByAdminId: string | null,
): string {
	const name = revokedByAdminDisplayName;
	const id = revokedByAdminId;
	const actor =
		name && id
			? `${name}（${id}）撤銷`
			: name
				? `${name} 撤銷`
				: id
					? `管理員（${id}）撤銷`
					: "未記錄操作者撤銷";
	return `${formatClockTime(revokedAt)} 由 ${actor}`;
}

function formatDuration(seconds: number): string {
	const minutes = Math.floor(seconds / 60);
	const rest = seconds % 60;
	return minutes > 0 ? `${minutes} 分 ${rest} 秒` : `${rest} 秒`;
}

export function sessionDurationText(
	durationSeconds: number,
	endedAt: string | null,
	status: DelegatedSessionStatus,
): string {
	if (status === "revoked" && endedAt === null) {
		return "未知（撤銷未記錄結束時刻）";
	}
	return formatDuration(durationSeconds);
}

export function delegationScopeDelta(
	before: readonly string[],
	after: readonly string[],
): { added: string[]; removed: string[] } {
	const beforeSet = new Set(before);
	const afterSet = new Set(after);
	return {
		added: after.filter((code) => !beforeSet.has(code)),
		removed: before.filter((code) => !afterSet.has(code)),
	};
}
