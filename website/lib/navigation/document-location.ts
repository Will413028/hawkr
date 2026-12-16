import { toBrowserHref } from "./resolve-url";

export function commitDocumentNavigation(
	target: string,
	replace = false,
): void {
	const url = toBrowserHref(target);
	if (replace) window.location.replace(url);
	else window.location.assign(url);
}
