export const LOCATION_CHANGE_EVENT = "hk:locationchange";

const queuedLocationChangeTargets = new WeakSet<EventTarget>();

export function scheduleLocationChangeEvent(target: EventTarget): void {
	if (queuedLocationChangeTargets.has(target)) return;
	queuedLocationChangeTargets.add(target);
	queueMicrotask(() => {
		queuedLocationChangeTargets.delete(target);
		target.dispatchEvent(new Event(LOCATION_CHANGE_EVENT));
	});
}

export const SCROLL_MANAGED_HISTORY_PATH_KEY = "__hkScrollManagedPath";

export function isScrollManagedHistoryState(
	state: unknown,
	pathname: string,
): boolean {
	if (!state || typeof state !== "object") return false;
	return (
		(state as Record<string, unknown>)[SCROLL_MANAGED_HISTORY_PATH_KEY] ===
		pathname
	);
}

export function isScrollManagedSamePathHistoryState(
	state: unknown,
	previousPathname: string | null,
	currentPathname: string,
): boolean {
	return (
		previousPathname === currentPathname &&
		isScrollManagedHistoryState(state, currentPathname)
	);
}
