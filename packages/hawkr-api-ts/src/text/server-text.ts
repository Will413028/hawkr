function isGoSpace(codePoint: number): boolean {
	if (codePoint <= 0xff) {
		return (
			(codePoint >= 0x09 && codePoint <= 0x0d) ||
			codePoint === 0x20 ||
			codePoint === 0x85 ||
			codePoint === 0xa0
		);
	}
	return (
		codePoint === 0x1680 ||
		(codePoint >= 0x2000 && codePoint <= 0x200a) ||
		codePoint === 0x2028 ||
		codePoint === 0x2029 ||
		codePoint === 0x202f ||
		codePoint === 0x205f ||
		codePoint === 0x3000
	);
}

export function trimGoSpace(text: string): string {
	const points = Array.from(text);
	let start = 0;
	let end = points.length;
	while (start < end && isGoSpace(points[start].codePointAt(0) ?? 0)) start++;
	while (end > start && isGoSpace(points[end - 1].codePointAt(0) ?? 0)) end--;
	return points.slice(start, end).join("");
}

export function goTrimmedRuneCount(text: string): number {
	let count = 0;
	for (const _ of trimGoSpace(text)) count++;
	return count;
}
