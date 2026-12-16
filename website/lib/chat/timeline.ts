import type { ChatMessage } from "./types";

export function compareMessages(a: ChatMessage, b: ChatMessage): number {
	if (a.seq !== null && b.seq !== null) return a.seq - b.seq;
	if (a.seq !== null) return -1;
	if (b.seq !== null) return 1;
	return (a.timeMs || 0) - (b.timeMs || 0);
}

export function sortTimeline(messages: ChatMessage[]): ChatMessage[] {
	return [...messages].sort(compareMessages);
}

export function upsertServerMessage(
	current: ChatMessage[] | undefined,
	next: ChatMessage,
): ChatMessage[] {
	const list = current ?? [];
	const i = list.findIndex(
		(m) => m.id === next.id || (next.seq !== null && m.seq === next.seq),
	);
	if (i < 0) return sortTimeline([...list, next]);
	const merged = [...list];
	merged[i] = next;
	return sortTimeline(merged);
}

export function reconcileOptimistic(
	current: ChatMessage[] | undefined,
	optimisticId: string,
	server: ChatMessage,
): ChatMessage[] {
	const without = (current ?? []).filter((m) => m.id !== optimisticId);
	return upsertServerMessage(without, server);
}

export function lastSeq(messages: ChatMessage[]): number {
	let max = 0;
	for (const m of messages) if (m.seq !== null && m.seq > max) max = m.seq;
	return max;
}

export function gapAfter(
	messages: ChatMessage[],
	incomingSeq: number,
): number | null {
	const last = lastSeq(messages);
	if (last === 0) return null;
	return incomingSeq > last + 1 ? last : null;
}
