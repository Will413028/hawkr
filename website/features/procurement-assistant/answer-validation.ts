import { type ErrorRef, errorRef } from "@/lib/errors/coded";

const MAX_SLOT_ANSWER_RUNES = 200;
const MAX_SPEC_ANSWER_RUNES = 500;

export function answerMaxLength(slotKey: string): number {
	return slotKey === "spec" ? MAX_SPEC_ANSWER_RUNES : MAX_SLOT_ANSWER_RUNES;
}

const NUMERIC_LIMITS: Record<string, number> = {
	quantity: 1_000_000,
	budget_per_unit: 10_000_000,
};

export function validateFreeTextAnswer(
	slotKey: string,
	value: string,
): ErrorRef | null {
	const answer = value.trim();
	if (!answer) return errorRef("procurement.answerEmpty");
	const maxLength = answerMaxLength(slotKey);
	if (Array.from(answer).length > maxLength) {
		return errorRef("procurement.answerTooLong", { max: maxLength });
	}

	const max = NUMERIC_LIMITS[slotKey];
	if (!max) return null;
	if (!/^\d+$/.test(answer)) {
		return errorRef("procurement.answerDigitsOnly", { field: slotKey });
	}
	const parsed = Number(answer);
	if (!Number.isSafeInteger(parsed) || parsed < 1 || parsed > max) {
		return errorRef("procurement.answerOutOfRange", { field: slotKey, max });
	}
	return null;
}
