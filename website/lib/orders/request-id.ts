export interface RequestAttempt {
	content: string;
	requestId: string;
}

export function emptyAttempt(): RequestAttempt {
	return { content: "", requestId: "" };
}

export function requestIdFor(
	attempt: RequestAttempt,
	input: unknown,
	createId: () => string = () => crypto.randomUUID(),
): string {
	const content = JSON.stringify(input, (_key, value) =>
		typeof value === "bigint" ? value.toString() : value,
	);
	if (attempt.content !== content) {
		attempt.content = content;
		attempt.requestId = createId();
	}
	return attempt.requestId;
}
