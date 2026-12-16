import { timestampDate } from "@bufbuild/protobuf/wkt";
import type { Deadline } from "@hawkr/api/gen/hawkr/common/v1alpha1/deadline_pb";
import { formatDateTimeShort } from "./format";

const MINUTE_MS = 60 * 1000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

export type DeadlineTone = "" | "warning" | "danger";

export interface DeadlineDisplay {
	text: string;

	tone: DeadlineTone;
}

export function durationText(ms: number): string {
	const total = Number.isFinite(ms) && ms > 0 ? ms : 0;
	if (total >= DAY_MS) {
		const days = Math.floor(total / DAY_MS);
		const hours = Math.floor((total % DAY_MS) / HOUR_MS);
		return hours === 0 ? `${days} 天` : `${days} 天 ${hours} 小時`;
	}
	if (total >= HOUR_MS) {
		const hours = Math.floor(total / HOUR_MS);
		const minutes = Math.floor((total % HOUR_MS) / MINUTE_MS);
		return minutes === 0 ? `${hours} 小時` : `${hours} 小時 ${minutes} 分`;
	}
	if (total >= MINUTE_MS) return `${Math.floor(total / MINUTE_MS)} 分`;
	return "不到 1 分";
}

export function deadlineDisplay(input: {
	due: Date | undefined;
	start: Date | undefined;
	now: Date;
}): DeadlineDisplay {
	const { due, start, now } = input;
	if (!due || Number.isNaN(due.getTime())) return { text: "-", tone: "" };
	const remaining = due.getTime() - now.getTime();
	if (remaining < 0) {
		return { text: `已逾期 ${durationText(-remaining)}`, tone: "danger" };
	}
	const length = start ? due.getTime() - start.getTime() : 0;
	const warning = length > 0 && remaining < length / 4;
	return {
		text: `剩 ${durationText(remaining)}`,
		tone: warning ? "warning" : "",
	};
}

export interface DeadlineView extends DeadlineDisplay {
	dueText: string | undefined;
}

export function deadlineView(
	deadline: Deadline | undefined,
	now: Date,
): DeadlineView {
	const due = deadline?.dueTime ? timestampDate(deadline.dueTime) : undefined;
	const start = deadline?.startTime
		? timestampDate(deadline.startTime)
		: undefined;
	return {
		...deadlineDisplay({ due, start, now }),
		dueText:
			due && !Number.isNaN(due.getTime())
				? formatDateTimeShort(due)
				: undefined,
	};
}
