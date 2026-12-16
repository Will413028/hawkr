const UNUSED_PRELOAD_PATTERN =
	/was preloaded using link preload but not used|preloaded.+not used within/iu;

export interface DocumentResourceHints {
	authoredPreloads: readonly string[];

	styleHints: readonly string[];

	appliedStylesheets: readonly string[];
}

export interface PartitionedStabilityWarnings {
	defects: string[];

	routeWarmups: string[];
}

export function warnedResourceUrl(message: string): string | null {
	return message.match(/The resource (\S+) was preloaded/iu)?.[1] ?? null;
}

export function partitionStabilityWarnings(
	warnings: readonly string[],
	hints: DocumentResourceHints,
): PartitionedStabilityWarnings {
	const styleHints = new Set(hints.styleHints);
	const appliedStylesheets = new Set(hints.appliedStylesheets);
	const authoredPreloads = new Set(hints.authoredPreloads);
	const defects: string[] = [];
	const routeWarmups: string[] = [];

	for (const warning of warnings) {
		const url = UNUSED_PRELOAD_PATTERN.test(warning)
			? warnedResourceUrl(warning)
			: null;
		const isRouteWarmup =
			url !== null &&
			styleHints.has(url) &&
			!appliedStylesheets.has(url) &&
			!authoredPreloads.has(url);
		(isRouteWarmup ? routeWarmups : defects).push(warning);
	}

	return { defects, routeWarmups };
}
