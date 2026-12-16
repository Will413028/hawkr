interface KillableGsapTween {
	kill: () => unknown;
}

interface PausableGsapTween {
	pause: () => unknown;
}

function isKillableGsapTween(value: unknown): value is KillableGsapTween {
	if (!value || (typeof value !== "object" && typeof value !== "function")) {
		return false;
	}

	return typeof Reflect.get(value, "kill") === "function";
}

function isPausableGsapTween(value: unknown): value is PausableGsapTween {
	if (!value || (typeof value !== "object" && typeof value !== "function")) {
		return false;
	}

	return typeof Reflect.get(value, "pause") === "function";
}

export function killGsapTweenCandidate(candidate: unknown): boolean {
	const candidates = Array.isArray(candidate) ? candidate : [candidate];
	let killed = false;

	for (const value of candidates) {
		if (!isKillableGsapTween(value)) continue;
		value.kill();
		killed = true;
	}

	return killed;
}

export function pauseGsapTweenCandidate(candidate: unknown): boolean {
	const candidates = Array.isArray(candidate) ? candidate : [candidate];
	let paused = false;

	for (const value of candidates) {
		if (!isPausableGsapTween(value)) continue;
		value.pause();
		paused = true;
	}

	return paused;
}
