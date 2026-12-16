import type { Code } from "@connectrpc/connect";
import type { DefaultErrorText } from "@hawkr/api/connect/errors";
import {
	createUiText,
	type Translate,
	type UiMessage,
} from "@hawkr/ui-text/format";
import { commonError, commonUnknown } from "@hawkr/ui-text/keys";
import { createTranslator, useTranslations } from "next-intl";
import { useMemo } from "react";
import { type AppLocale, messagesFor } from "@/lib/intl/config";

export type UiText = (m: UiMessage) => string;

export function uiTextFor(locale: AppLocale): UiText {
	return createUiText(
		createTranslator({
			locale,
			messages: messagesFor(locale),
			namespace: "uitext",
		}) as unknown as Translate,
	);
}

export function useUiText(): UiText {
	const t = useTranslations("uitext") as unknown as Translate;
	return useMemo(() => createUiText(t), [t]);
}

export function optionalText(
	ut: UiText,
	m: UiMessage | undefined,
): string | undefined {
	return m === undefined ? undefined : ut(m);
}

export function defaultErrorTextFor(locale: AppLocale): DefaultErrorText {
	const ut = uiTextFor(locale);
	return (code) => ut(commonError(code) ?? commonUnknown());
}

export function useDefaultErrorText(): DefaultErrorText {
	const t = useTranslations("uitext") as unknown as Translate;
	return useMemo(() => {
		const ut = createUiText(t);
		return (code: Exclude<Code, Code.Canceled>) =>
			ut(commonError(code) ?? commonUnknown());
	}, [t]);
}
