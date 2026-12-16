"use client";

import { useRouter as useNextRouter } from "next/navigation";
import * as React from "react";
import { localizeHref } from "./navigation";
import { useRoutedLocale } from "./routed-locale";

export function useLocalizedHref(href: string): string {
	return localizeHref(href, useRoutedLocale());
}

export function useRouter() {
	const router = useNextRouter();
	const locale = useRoutedLocale();
	return React.useMemo(
		() => ({
			...router,
			push: (...[href, ...rest]: Parameters<typeof router.push>) =>
				router.push(localizeHref(href, locale), ...rest),
			replace: (...[href, ...rest]: Parameters<typeof router.replace>) =>
				router.replace(localizeHref(href, locale), ...rest),
			prefetch: (...[href, ...rest]: Parameters<typeof router.prefetch>) =>
				router.prefetch(localizeHref(href, locale), ...rest),
		}),
		[router, locale],
	);
}
