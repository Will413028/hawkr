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

export function sessionEndText(
	endTime: Timestamp | undefined,
	status: DelegationStatus,
): string {
	if (endTime) return formatClockTime(endTime);
	const open = sessionOpenEndText(status);
	if (open !== undefined) return open;
	return `${sessionStatusText(status)}（未記錄時刻）`;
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
