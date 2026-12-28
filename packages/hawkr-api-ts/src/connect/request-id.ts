export interface RequestIdSlot {
	key: string;
	id: string;
}

export function isResend(slot: RequestIdSlot | null, key: string): boolean {
	return slot !== null && slot.key === key;
}

export function requestIdFor(
	slot: RequestIdSlot | null,
	key: string,
	generate: () => string,
): RequestIdSlot {
	if (slot && isResend(slot, key)) return slot;
	return { key, id: generate() };
}
