import { stripLocale } from "@/lib/intl/paths";

export function isNavPathActive(rawPathname: string, href: string): boolean {
	const pathname = stripLocale(rawPathname);
	const hrefPathname = stripLocale(href.split(/[?#]/, 1)[0] || "/");
	if (hrefPathname === "/") return pathname === "/";
	return pathname === hrefPathname || pathname.startsWith(`${hrefPathname}/`);
}
