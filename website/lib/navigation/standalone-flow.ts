import { stripLocale } from "@/lib/intl/paths";

const STANDALONE_FLOW_ROOTS = ["/seller/onboarding"] as const;

export function isStandaloneFlowPath(
	rawPathname: string | null | undefined,
): boolean {
	if (!rawPathname) return false;
	const pathname = stripLocale(rawPathname);
	return STANDALONE_FLOW_ROOTS.some(
		(root) => pathname === root || pathname.startsWith(`${root}/`),
	);
}

export function isStandaloneFlowTransition(
	sourcePath: string | null | undefined,
	targetPath: string | null | undefined,
): boolean {
	return isStandaloneFlowPath(sourcePath) || isStandaloneFlowPath(targetPath);
}
