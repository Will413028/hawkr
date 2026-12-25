import { stripLocale } from "@/lib/intl/paths";
import { EARNINGS_PATH } from "@/lib/seller/earnings-path";
import type { RoleSlot } from "./storage";

export type RequiredAccess = RoleSlot | "account";

interface AccessClass {
	workspace: RoleSlot | null;

	owns: (account: { signedIn: boolean; hasSeller: boolean }) => boolean;
}

export const ACCESS_CLASSES: Record<RequiredAccess, AccessClass> = {
	buyer: { workspace: "buyer", owns: ({ signedIn }) => signedIn },
	seller: { workspace: "seller", owns: ({ hasSeller }) => hasSeller },
	account: { workspace: null, owns: ({ signedIn }) => signedIn },
};

const ACCESS_RULES: ReadonlyArray<{
	access: RequiredAccess;
	prefixes: readonly string[];
}> = [
	{ access: "buyer", prefixes: ["/account", "/checkout"] },
	{ access: "account", prefixes: [EARNINGS_PATH] },
	{
		access: "seller",
		prefixes: ["/seller-center"],
	},
	{
		access: "account",
		prefixes: ["/seller/measures", "/seller/inquiries"],
	},
];

export function roleLabel(slot: RoleSlot) {
	return slot === "seller" ? "賣家" : "買家";
}

export function safeRedirectPath(value: string | null | undefined) {
	if (!value?.startsWith("/")) return "";
	if (value.startsWith("//")) return "";
	if (value.includes("\\")) return "";
	for (let i = 0; i < value.length; i++) {
		const code = value.charCodeAt(i);
		if (code <= 0x1f || code === 0x7f) return "";
	}
	return value;
}

export function loginPath(
	params: {
		role?: RoleSlot;
		error?: string;
		redirect?: string;

		provider?: string;
	} = {},
) {
	const qs = new URLSearchParams();
	if (params.role) qs.set("role", params.role);
	if (params.error) qs.set("error", params.error);
	if (params.redirect) qs.set("redirect", params.redirect);
	if (params.provider) qs.set("provider", params.provider);
	const s = qs.toString();
	return s ? `/login?${s}` : "/login";
}

export function requiredAccessForPath(pathname: string): RequiredAccess | null {
	const path = stripLocale(pathname);
	for (const { access, prefixes } of ACCESS_RULES) {
		if (
			prefixes.some(
				(prefix) => path === prefix || path.startsWith(`${prefix}/`),
			)
		) {
			return access;
		}
	}
	return null;
}

export function workspaceOfPath(pathname: string): RoleSlot | null {
	const access = requiredAccessForPath(pathname);
	return access ? ACCESS_CLASSES[access].workspace : null;
}

export function defaultPathForRole(slot: RoleSlot | null | undefined) {
	return slot === "seller" ? "/seller-center/dashboard" : "/";
}

export function redirectForRole(
	redirect: string,
	slot: RoleSlot | null | undefined,
) {
	const safeRedirect = safeRedirectPath(redirect);
	if (!safeRedirect) return defaultPathForRole(slot);
	const pathname = new URL(safeRedirect, "https://hawkr.local").pathname;
	const workspace = workspaceOfPath(pathname);
	if (workspace && workspace !== slot) {
		return defaultPathForRole(slot);
	}
	return safeRedirect;
}
