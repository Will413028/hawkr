import { stripLocale } from "@/lib/intl/paths";

const DELEGATED_WORKSPACE_ROOT = "/adm";

export function isDelegatedWorkspacePath(
	rawPathname: string | null | undefined,
): boolean {
	if (!rawPathname) return false;
	const pathname = stripLocale(rawPathname);
	return (
		pathname === DELEGATED_WORKSPACE_ROOT ||
		pathname.startsWith(`${DELEGATED_WORKSPACE_ROOT}/`)
	);
}
