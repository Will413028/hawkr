import type { Identity } from "./storage";

export type SessionState =
	| { status: "signedIn"; identity: Identity }
	| { status: "guest" }
	| { status: "unavailable" };

export type AuthStatus = "unknown" | SessionState["status"];

export const SESSION_RETRY_BACKOFF_MS = [1500, 3000, 6000] as const;
