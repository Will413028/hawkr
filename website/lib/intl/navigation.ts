import { createNavigation } from "next-intl/navigation";
import { routing } from "@/i18n/routing";
import type { AppLocale } from "./locales";
import {
	isLocalizablePagePath,
	isRootRelativeHref,
	splitLocale,
} from "./paths";

const navigation = createNavigation(routing);

const { getPathname } = navigation;
export const { redirect, usePathname } = navigation;

export function localizeTarget<T>(target: T, locale: AppLocale): T {
	return (
		typeof target === "string" ? localizeHref(target, locale) : target
	) as T;
}

export function localizeHref(href: string, locale: AppLocale): string {
	if (!isRootRelativeHref(href)) return href;
	const cut = href.search(/[?#]/);
	const path = cut === -1 ? href : href.slice(0, cut);
	const rest = cut === -1 ? "" : href.slice(cut);
	const explicit = splitLocale(path);
	const base = explicit.locale ? explicit.pathname : path;
	if (!isLocalizablePagePath(base)) return href;
	return `${getPathname({ href: base, locale: explicit.locale ?? locale })}${rest}`;
}
