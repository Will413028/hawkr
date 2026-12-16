import {
	formatTaipeiMonthDayTime,
	formatTaipeiTime,
	taipeiParts,
} from "@/lib/date/taipei";
import type { ProcurementChatTurn } from "./types";

export const TRANSCRIPT_GROUP_GAP_MS = 15 * 60 * 1000;

export function shouldStartGroup(
	turn: ProcurementChatTurn,
	previous: ProcurementChatTurn | undefined,
): boolean {
	if (!turn.createdAt) return false;
	if (!previous?.createdAt) return true;
	if (turn.createdAt - previous.createdAt >= TRANSCRIPT_GROUP_GAP_MS) {
		return true;
	}
	const current = taipeiParts(turn.createdAt);
	const before = taipeiParts(previous.createdAt);
	if (!current || !before) return false;
	return (
		current.year !== before.year ||
		current.month !== before.month ||
		current.day !== before.day
	);
}

export function groupLabel(createdAt: number, now: number = createdAt): string {
	const turnDay = taipeiParts(createdAt);
	const today = taipeiParts(now);
	if (!turnDay || !today) return "";
	const sameDay =
		turnDay.year === today.year &&
		turnDay.month === today.month &&
		turnDay.day === today.day;
	return sameDay
		? formatTaipeiTime(createdAt)
		: formatTaipeiMonthDayTime(createdAt);
}
