import { NextIntlClientProvider } from "next-intl";
import * as React from "react";
import { defaultLocale, messagesFor } from "@/lib/intl/config";

export function IntlTestWrapper({ children }: { children: React.ReactNode }) {
	return React.createElement(NextIntlClientProvider, {
		locale: defaultLocale,
		messages: messagesFor(defaultLocale),
		children,
	});
}
