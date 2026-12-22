const MAX_SLOT_ANSWER_RUNES = 200;
const MAX_SPEC_ANSWER_RUNES = 500;

export function answerMaxLength(slotKey: string): number {
	return slotKey === "spec" ? MAX_SPEC_ANSWER_RUNES : MAX_SLOT_ANSWER_RUNES;
}

const NUMERIC_LIMITS: Record<string, { label: string; max: number }> = {
	quantity: { label: "數量", max: 1_000_000 },
	budget_per_unit: { label: "單價預算", max: 10_000_000 },
};

export function validateFreeTextAnswer(
	slotKey: string,
	value: string,
): string | null {
	const answer = value.trim();
	if (!answer) return "請先輸入答案。";
	const maxLength = answerMaxLength(slotKey);
	if (Array.from(answer).length > maxLength) {
		return `單一條件最多 ${maxLength} 字。`;
	}

	const numeric = NUMERIC_LIMITS[slotKey];
	if (!numeric) return null;
	if (!/^\d+$/.test(answer)) {
		return `${numeric.label}請只輸入數字，例如 50。`;
	}
	const parsed = Number(answer);
	if (!Number.isSafeInteger(parsed) || parsed < 1 || parsed > numeric.max) {
		return `${numeric.label}需介於 1 與 ${numeric.max.toLocaleString("zh-TW")} 之間。`;
	}
	return null;
}
