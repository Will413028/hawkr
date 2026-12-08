import type { AuthStatus } from "./session-state";

export type AuthRailMode = "skeleton" | "guest" | "buyer" | "seller";

export interface AuthRailInput {
	status: AuthStatus;
	activeRole: "buyer" | "seller" | null;
}

export function resolveAuthRailMode({
	status,
	activeRole,
}: AuthRailInput): AuthRailMode {
	if (status === "unknown" || status === "unavailable") return "skeleton";
	if (status === "guest") return "guest";
	return activeRole === "buyer" ? "buyer" : "seller";
}
