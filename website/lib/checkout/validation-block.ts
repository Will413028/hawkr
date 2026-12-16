export function checkoutValidationBlock(input: {
	valid: boolean | null;
	deliveryTemp: string | null;
	validationErrors: readonly { errorMessage: string }[];
	fallback: string;
}): string | null {
	if (input.valid === null) return null;
	if (input.valid && input.deliveryTemp != null) return null;
	const first = input.validationErrors.find((e) => e.errorMessage.trim());
	return first ? first.errorMessage : input.fallback;
}
