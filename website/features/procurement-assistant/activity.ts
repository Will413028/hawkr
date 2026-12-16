import type { ProcurementStepStatusValue } from "@/lib/codemeta/enums";

export type AgentActivityStatus = ProcurementStepStatusValue;

export interface AgentActivityEvent {
	rowId: string;

	code: string;

	label: string;

	status: AgentActivityStatus;

	parentRowId?: string;

	count?: string;

	text: string;
}

export interface ActivityRow extends AgentActivityEvent {
	children: AgentActivityEvent[];
}

export function groupActivityRows(
	events: readonly AgentActivityEvent[],
): ActivityRow[] {
	const topLevel: ActivityRow[] = [];
	const byRowId = new Map<string, ActivityRow>();

	for (const event of events) {
		const parent =
			event.parentRowId === undefined
				? undefined
				: byRowId.get(event.parentRowId);
		if (parent) {
			parent.children.push(event);
			continue;
		}
		const row: ActivityRow = { ...event, children: [] };
		topLevel.push(row);
		byRowId.set(row.rowId, row);
	}

	return topLevel;
}

const ACTIVITY_STATUS_LABEL: Record<AgentActivityStatus, string> = {
	PENDING: "等待中",
	RUNNING: "進行中",
	WAITING_FOR_INPUT: "等你回覆",
	SUCCEEDED: "已完成",
	FAILED: "沒過",
	SKIPPED: "略過",
	CANCELLED: "已取消",
};

export function activityStatusLabel(status: AgentActivityStatus): string {
	return ACTIVITY_STATUS_LABEL[status];
}

const ACTIVITY_TEXT_MAX_DISPLAY_LEN = 80;

export function activityLabel(event: AgentActivityEvent): string {
	const source = event.text !== "" ? event.text : event.label;
	if (source === "") return "處理中…";
	const chars = [...source];
	return chars.length > ACTIVITY_TEXT_MAX_DISPLAY_LEN
		? `${chars.slice(0, ACTIVITY_TEXT_MAX_DISPLAY_LEN).join("")}…`
		: source;
}

export function mergeLiveActivity(
	events: AgentActivityEvent[],
	next: AgentActivityEvent,
): AgentActivityEvent[] {
	const idx = events.findIndex((e) => e.rowId === next.rowId);
	if (idx === -1) return [...events, next];
	const prev = events[idx];
	if (next.text === "" && prev.text !== "") return events;
	const out = [...events];
	out[idx] = next;
	return out;
}

export function lastRunningActivity(
	events: readonly AgentActivityEvent[],
): AgentActivityEvent | null {
	for (let i = events.length - 1; i >= 0; i -= 1) {
		if (events[i].status === "RUNNING") return events[i];
	}
	return null;
}
