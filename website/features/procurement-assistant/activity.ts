import { StepStatus } from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { procurementStepStatus } from "@hawkr/ui-text/keys";
import { optionalText, type UiText } from "@/lib/i18n/ui-text";

export interface AgentActivityEvent {
	rowId: string;

	code: string;

	label: string;

	status: StepStatus;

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

export function activityStatusLabel(
	ut: UiText,
	status: StepStatus,
): string | undefined {
	return optionalText(ut, procurementStepStatus(status));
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
		if (events[i].status === StepStatus.RUNNING) return events[i];
	}
	return null;
}
