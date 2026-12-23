import { TAIPEI_UTC_OFFSET_MS } from "@/lib/date/taipei";

const MIN_LEAD_MS = 5 * 60 * 1000;
const MAX_LEAD_MS = 90 * 24 * 60 * 60 * 1000;
const INPUT_PATTERN = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/;

export type ScheduleProblem = "timeRequired" | "timeTooSoon" | "timeTooLate";

export function toTaipeiInput(epochMs: number): string {
	return new Date(epochMs + TAIPEI_UTC_OFFSET_MS).toISOString().slice(0, 16);
}

export function scheduleInputBounds(now = Date.now()): {
	min: string;
	max: string;
} {
	return {
		min: toTaipeiInput(now + MIN_LEAD_MS),
		max: toTaipeiInput(now + MAX_LEAD_MS),
	};
}

export function readScheduleInput(
	value: string,
	now = Date.now(),
): { time: Date } | { problem: ScheduleProblem } {
	const at = INPUT_PATTERN.test(value)
		? Date.parse(`${value}:00+08:00`)
		: Number.NaN;
	if (!Number.isFinite(at)) return { problem: "timeRequired" };
	if (at < now + MIN_LEAD_MS) return { problem: "timeTooSoon" };
	if (at > now + MAX_LEAD_MS) return { problem: "timeTooLate" };
	return { time: new Date(at) };
}
