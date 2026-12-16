import { activeLocale } from "@/lib/intl/active-locale";
import { localizeHref } from "@/lib/intl/navigation";

export function toBrowserHref(target: string): string {
	return localizeHref(target, activeLocale());
}

export function resolveNavigationUrl(
	target: string,
	base: string = window.location.href,
): URL | null {
	try {
		return new URL(toBrowserHref(target), base);
	} catch {
		return null;
	}
}
