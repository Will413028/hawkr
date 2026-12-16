import { type AppLocale, defaultLocale } from "@/lib/intl/locales";
import { splitLocale } from "@/lib/intl/paths";
import { effectiveActiveRole } from "./active-role";
import {
	ACCESS_CLASSES,
	defaultPathForRole,
	loginPath,
	type RequiredAccess,
	safeRedirectPath,
} from "./redirect";
import type { SessionState } from "./session-state";

export type ZoneDecision =
	| { kind: "allow" }
	| { kind: "unavailable" }
	| { kind: "redirect"; href: string; locale: AppLocale };

export function decideZone(
	required: RequiredAccess,
	session: SessionState,
	returnPath: string | null,
): ZoneDecision {
	const safeReturn = safeRedirectPath(returnPath);
	const locale =
		splitLocale(safeReturn.split(/[?#]/)[0] ?? "").locale ?? defaultLocale;
	if (session.status === "unavailable") return { kind: "unavailable" };
	const { workspace, owns } = ACCESS_CLASSES[required];
	if (session.status === "guest") {
		return {
			kind: "redirect",
			href: loginPath({
				...(workspace ? { role: workspace } : {}),
				...(safeReturn ? { redirect: safeReturn } : {}),
			}),
			locale,
		};
	}
	const allowed = owns({
		signedIn: true,
		hasSeller: session.identity.isSeller,
	});
	if (allowed) return { kind: "allow" };
	return {
		kind: "redirect",
		href: defaultPathForRole(effectiveActiveRole(session.identity, null)),
		locale,
	};
}
