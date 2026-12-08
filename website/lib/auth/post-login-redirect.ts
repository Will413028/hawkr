import {
	canUsePerspective,
	effectiveActiveRole,
	getStoredActiveRole,
	type RoleSlot,
} from "./active-role";
import {
	ACCESS_CLASSES,
	defaultPathForRole,
	requiredAccessForPath,
	safeRedirectPath,
	workspaceOfPath,
} from "./redirect";
import type { Identity } from "./storage";

const SELLER_ONBOARDING_PATH = "/seller/onboarding";

export function sellerWorkspaceRedirect(redirectAfter: string): string {
	return (
		requestedSellerWorkspaceRedirect(redirectAfter) ??
		defaultPathForRole("seller")
	);
}

function requestedSellerWorkspaceRedirect(
	redirectAfter: string,
): string | null {
	const safeRedirect = safeRedirectPath(redirectAfter);
	if (!safeRedirect) return null;

	const pathname = new URL(safeRedirect, "https://hawkr.local").pathname;
	if (
		workspaceOfPath(pathname) === "seller" ||
		pathname === SELLER_ONBOARDING_PATH
	) {
		return safeRedirect;
	}

	return null;
}

export function sellerPostLoginRedirect(
	redirectAfter: string,
	needsOnboarding: boolean | undefined,
	hasSellerRole = true,
): string {
	const requestedWorkspaceRedirect =
		requestedSellerWorkspaceRedirect(redirectAfter);
	const workspaceRedirect =
		requestedWorkspaceRedirect ?? defaultPathForRole("seller");
	if (needsOnboarding === false && hasSellerRole) return workspaceRedirect;

	const alreadyTargetsOnboarding =
		workspaceRedirect === SELLER_ONBOARDING_PATH ||
		workspaceRedirect.startsWith(`${SELLER_ONBOARDING_PATH}?`);
	if (alreadyTargetsOnboarding) return workspaceRedirect;

	return requestedWorkspaceRedirect
		? `${SELLER_ONBOARDING_PATH}?redirect=${encodeURIComponent(requestedWorkspaceRedirect)}`
		: SELLER_ONBOARDING_PATH;
}

function isAccountPath(redirect: string): boolean {
	const safeRedirect = safeRedirectPath(redirect);
	if (!safeRedirect) return false;
	const pathname = new URL(safeRedirect, "https://hawkr.local").pathname;
	const access = requiredAccessForPath(pathname);
	return access !== null && ACCESS_CLASSES[access].workspace === null;
}

interface ResolvePostLoginTargetInput {
	requestedRole: RoleSlot | null;
	redirectAfter: string;

	account: Pick<Identity, "isSeller">;
	needsOnboarding: boolean | undefined;

	storedRole?: RoleSlot | null;
}

export interface PostLoginTarget {
	activeRole: RoleSlot | null;

	destination: string;
}

export function resolvePostLoginTarget({
	requestedRole,
	redirectAfter,
	account,
	needsOnboarding,
	storedRole = getStoredActiveRole(),
}: ResolvePostLoginTargetInput): PostLoginTarget {
	const requestedRoleIsOwned =
		requestedRole !== null && canUsePerspective(account, requestedRole);
	const activeRole = requestedRoleIsOwned
		? requestedRole
		: effectiveActiveRole(account, storedRole);
	const hasSellerRole = account.isSeller;

	if (isAccountPath(redirectAfter)) {
		return { activeRole, destination: safeRedirectPath(redirectAfter) };
	}

	if (requestedRole === "seller" || activeRole === "seller") {
		return {
			activeRole,
			destination: sellerPostLoginRedirect(
				redirectAfter,
				needsOnboarding,
				hasSellerRole,
			),
		};
	}

	return { activeRole, destination: redirectAfter };
}
