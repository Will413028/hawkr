import type { Code } from "@connectrpc/connect";
import type { DefaultErrorText } from "@hawkr/api/connect/errors";
import type { RejectReason } from "@hawkr/api/connect/upload";
import {
	createUiText,
	type Translate,
	type UiMessage,
} from "@hawkr/ui-text/format";
import {
	commonError,
	commonUnknown,
	mediaRejectReason,
} from "@hawkr/ui-text/keys";
import { createTranslator, useTranslations } from "next-intl";
import { useCallback, useMemo } from "react";
import type { ErrorRef } from "@/lib/errors/coded";
import { errorRefTextFor } from "@/lib/i18n/error-ref-text";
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

export type ErrorTexts = DefaultErrorText & {
	coded: (ref: ErrorRef) => string;
	uploadRejected: (reason: RejectReason) => string;
};

export function defaultErrorTextFor(locale: AppLocale): ErrorTexts {
	const ut = uiTextFor(locale);
	return Object.assign(
		(code: Exclude<Code, Code.Canceled>) =>
			ut(commonError(code) ?? commonUnknown()),
		{
			coded: (ref: ErrorRef) => errorRefTextFor(locale, ref),
			uploadRejected: (reason: RejectReason) =>
				ut(mediaRejectReason(reason) ?? commonUnknown()),
		},
	);
}

export function useErrorRefText(): (ref: ErrorRef) => string {
	const t = useTranslations("errors") as unknown as (
		key: string,
		values?: ErrorRef["values"],
	) => string;
	return useCallback((ref: ErrorRef) => t(ref.code, ref.values), [t]);
}

export function useDefaultErrorText(): ErrorTexts {
	const t = useTranslations("uitext") as unknown as Translate;
	const coded = useErrorRefText();
	return useMemo(() => {
		const ut = createUiText(t);
		return Object.assign(
			(code: Exclude<Code, Code.Canceled>) =>
				ut(commonError(code) ?? commonUnknown()),
			{
				coded,
				uploadRejected: (reason: RejectReason) =>
					ut(mediaRejectReason(reason) ?? commonUnknown()),
			},
		);
	}, [t, coded]);
}
