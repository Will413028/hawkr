import type { RoleSlot } from "@/lib/auth/active-role";
import type { ChatSide } from "./types";

export function chatWorkspaceRole(pathname: string): RoleSlot {
	return pathname.startsWith("/seller-center") ? "seller" : "buyer";
}

export function chatSideOf(role: RoleSlot | null | undefined): ChatSide {
	return role === "seller" ? "store" : "buyer";
}
