export const SEO_DESCRIPTION_MAX = 160;

export const MIN_STANDALONE_TEXT = 10;

export const TITLE_SEPARATOR = " | ";

export function codePointLength(text: string): number {
	return Array.from(text).length;
}

export function truncateSummary(
	text: string,
	max = SEO_DESCRIPTION_MAX,
): string {
	const chars = Array.from(text.trim());
	if (chars.length <= max) return chars.join("");
	return `${chars
		.slice(0, max - 1)
		.join("")
		.trimEnd()}…`;
}

export function joinTitleSegments(
	segments: ReadonlyArray<string | null | undefined>,
): string {
	const kept: string[] = [];
	for (const raw of segments) {
		const segment = (raw ?? "").trim();
		if (!segment || kept[kept.length - 1] === segment) continue;
		kept.push(segment);
	}
	return kept.join(TITLE_SEPARATOR);
}
