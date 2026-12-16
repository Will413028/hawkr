import type { UiMessage } from "./message";

export type { DefaultErrorText, UiMessage } from "./message";

export type Translate = (
	key: string,
	values?: Record<string, string | number>,
) => string;

export function formatUiMessage(translate: Translate, m: UiMessage): string {
	const values: Record<string, string | number> = {};
	for (const [name, value] of Object.entries(m.values ?? {})) {
		values[name] =
			typeof value === "object" ? formatUiMessage(translate, value) : value;
	}
	return translate(m.key, values);
}

export function createUiText(translate: Translate): (m: UiMessage) => string {
	return (m) => formatUiMessage(translate, m);
}
