const resets = new Map<string, () => void>();

export function registerLocalPrivateReset(
	key: string,
	reset: () => void,
): void {
	resets.set(key, reset);
}

export function runLocalPrivateReset(key: string): void {
	resets.get(key)?.();
}
