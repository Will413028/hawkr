export function displayLength(input: string): number {
	let total = 0;
	for (const ch of input) {
		const cp = ch.codePointAt(0) ?? 0;
		total += cp <= 0x7f ? 1 : 2;
	}
	return total;
}

const DISPLAY_LENGTH_HINT = "（中文 1 字算 2、英文 1 字算 1）";

export interface DisplayLengthOptions {
	label: string;

	min: number;

	max: number;
}

export function checkDisplayLength(
	value: string,
	{ label, min, max }: DisplayLengthOptions,
): string | null {
	const trimmed = value.trim();
	const len = displayLength(trimmed);
	if (len < min) {
		return `${label}至少需 ${min} 個字${DISPLAY_LENGTH_HINT}`;
	}
	if (len > max) {
		return `${label}最多 ${max} 個字${DISPLAY_LENGTH_HINT}`;
	}
	return null;
}
