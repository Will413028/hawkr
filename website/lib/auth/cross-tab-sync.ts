import {
	ACTIVE_ROLE_STORAGE_KEY,
	canUsePerspective,
	parseRole,
	type RoleSlot,
} from "./active-role";
import type { AuthStatus } from "./session-state";

export function reduceStorageEvent(
	event: Pick<StorageEvent, "key" | "newValue">,
	account: { isSeller: boolean } | null,
): RoleSlot | null {
	if (event.key !== ACTIVE_ROLE_STORAGE_KEY || account == null) return null;
	const next = parseRole(event.newValue);
	return next && canUsePerspective(account, next) ? next : null;
}

export const SESSION_CHANNEL_NAME = "hk-auth-session";

export interface SessionAnnouncement {
	accountId: string | null;
}

export function parseSessionAnnouncement(
	data: unknown,
): SessionAnnouncement | null {
	if (typeof data !== "object" || data === null) return null;
	const accountId = (data as { accountId?: unknown }).accountId;
	if (accountId === null) return { accountId: null };
	if (typeof accountId === "string" && accountId !== "") return { accountId };
	return null;
}

export type PeerAction = "ignore" | "refresh" | "reload";

export function peerAction(
	announcement: SessionAnnouncement,
	current: { status: AuthStatus; accountId: string | undefined },
): PeerAction {
	if (current.status === "unknown") return "ignore";
	if (current.status === "unavailable") return "refresh";
	if (announcement.accountId === (current.accountId ?? null)) return "ignore";
	return current.status === "signedIn" ? "reload" : "refresh";
}

export interface SessionChannel {
	announce: (accountId: string | null) => void;
	close: () => void;
}

export function openSessionChannel(
	onAnnouncement: (announcement: SessionAnnouncement) => void,
): SessionChannel | null {
	if (typeof BroadcastChannel === "undefined") return null;
	const channel = new BroadcastChannel(SESSION_CHANNEL_NAME);
	channel.onmessage = (event: MessageEvent) => {
		const announcement = parseSessionAnnouncement(event.data);
		if (announcement) onAnnouncement(announcement);
	};
	return {
		announce: (accountId) => channel.postMessage({ accountId }),
		close: () => channel.close(),
	};
}
