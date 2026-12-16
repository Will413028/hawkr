import { type Timestamp, timestampDate } from "@bufbuild/protobuf/wkt";
import type { DelegationStatus } from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { formatDateTime } from "@/lib/format";
import {
	sessionDurationUnknownText,
	sessionOpenEndText,
	sessionStatusText,
} from "./labels";

export function formatClockTime(ts: Timestamp | undefined): string {
	if (!ts) return "—";
	return formatDateTime(timestampDate(ts));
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
	endTime: Timestamp | undefined,
	status: DelegationStatus,
): string {
	if (endTime) return formatClockTime(endTime);
	const open = sessionOpenEndText(status);
	if (open !== undefined) return open;
	return `${sessionStatusText(status)}（未記錄時刻）`;
}

export function sessionRevokedByText(
	revokeTime: Timestamp | undefined,
	revokedByDisplayName: string | undefined,
	revokedByAdminId: string | undefined,
): string {
	const name = revokedByDisplayName;
	const id = revokedByAdminId;
	const actor =
		name && id
			? `${name}（${id}）撤銷`
			: name
				? `${name} 撤銷`
				: id
					? `管理員（${id}）撤銷`
					: "未記錄操作者撤銷";
	return `${formatClockTime(revokeTime)} 由 ${actor}`;
}

function formatDuration(seconds: number): string {
	const minutes = Math.floor(seconds / 60);
	const rest = seconds % 60;
	return minutes > 0 ? `${minutes} 分 ${rest} 秒` : `${rest} 秒`;
}

export function sessionDurationText(
	durationSeconds: number,
	endTime: Timestamp | undefined,
	status: DelegationStatus,
): string {
	const unknown = sessionDurationUnknownText(status);
	if (unknown !== undefined && endTime === undefined) return unknown;
	return formatDuration(durationSeconds);
}

export function delegationScopeDelta<T>(
	before: readonly T[],
	after: readonly T[],
): { added: T[]; removed: T[] } {
	const beforeSet = new Set(before);
	const afterSet = new Set(after);
	return {
		added: after.filter((code) => !beforeSet.has(code)),
		removed: before.filter((code) => !afterSet.has(code)),
	};
}
