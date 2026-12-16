import { render } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactElement } from "react";
import { defaultLocale, messagesFor } from "@/lib/intl/config";

export function renderWithIntl(
	ui: ReactElement,
	options: {
		theme?: "light" | "dark";
		textScale?: number;
		frameMaxWidth?: number;
	} = {},
) {
	const root = document.documentElement;
	root.lang = "zh-Hant";
	root.classList.add("hk-font-rounded");
	root.dataset.theme = options.theme ?? "light";
	if (options.textScale !== undefined) {
		root.style.fontSize = `${Number((options.textScale * 100).toFixed(4))}%`;
		root.style.setProperty("--hk-text-scale", String(options.textScale));
	}
	return render(
		<NextIntlClientProvider
			locale={defaultLocale}
			messages={messagesFor(defaultLocale)}
			timeZone="Asia/Taipei"
		>
			{options.frameMaxWidth === undefined ? (
				ui
			) : (
				<div style={{ width: "100%", maxWidth: options.frameMaxWidth }}>
					{ui}
				</div>
			)}
		</NextIntlClientProvider>,
	);
}
