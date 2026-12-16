import type { RoleSlot } from "@/lib/auth/active-role";
import type { AuthStatus } from "@/lib/auth/session-state";

export type FollowGate =
	| "checking"
	| "guest"
	| "unavailable"
	| "switchRole"
	| "ready";

export function followGate(
	status: AuthStatus,
	activeRole: RoleSlot | null,
): FollowGate {
	if (status === "unknown") return "checking";
	if (status === "guest") return "guest";
	if (status === "unavailable") return "unavailable";
	return activeRole === "buyer" ? "ready" : "switchRole";
}
