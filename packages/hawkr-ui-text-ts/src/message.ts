import type { UiTextKey } from "./keys.gen";

export interface UiMessage<K extends UiTextKey = UiTextKey> {
	key: K;

	values?: Record<string, string | number | UiMessage>;
}

export type { DefaultErrorText } from "@hawkr/api/connect/errors";
